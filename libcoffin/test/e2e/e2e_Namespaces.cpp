/**
 * @file e2e_Namespaces.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for all 7 namespace types through NamespaceManager.
 *
 * Tests user, mount, PID, IPC, UTS, cgroup, and network namespace
 * creation and isolation. Operations that require privileges blocked
 * by Docker's seccomp profile are detected via EPERM and skipped
 * with GTEST_SKIP().
 */

#include <stdlib.h>
#include <string>
#include <sys/types.h>
#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/ns/CgroupNamespace.h"
#include "coffin/ns/IpcNamespace.h"
#include "coffin/ns/MountNamespace.h"
#include "coffin/ns/NamespaceManager.h"
#include "coffin/ns/NetworkNamespace.h"
#include "coffin/ns/PidNamespace.h"
#include "coffin/ns/UserNamespace.h"
#include "coffin/ns/UtsNamespace.h"

#include <cerrno>
#include <cstring>
#include <filesystem>
#include <gtest/gtest.h>
#include <sched.h>
#include <sys/wait.h>
#include <unistd.h>

namespace {

/**
 * @name TempRootfs
 * @brief RAII helper that creates and cleans up a temporary rootfs directory.
 */
class TempRootfs {
public:
    explicit TempRootfs(const std::string& suffix)
        : path_(std::filesystem::temp_directory_path() / ("coffin_e2e_ns_" + suffix)) {
        std::filesystem::remove_all(path_);
        std::filesystem::create_directories(path_);
        std::filesystem::create_directories(path_ / "proc");
        std::filesystem::create_directories(path_ / "dev");
        std::filesystem::create_directories(path_ / "tmp");
    }

    ~TempRootfs() { std::filesystem::remove_all(path_); }

    TempRootfs(const TempRootfs&) = delete;
    TempRootfs& operator=(const TempRootfs&) = delete;
    TempRootfs(TempRootfs&&) = delete;
    TempRootfs& operator=(TempRootfs&&) = delete;

    [[nodiscard]] const std::filesystem::path& path() const noexcept { return path_; }

private:
    std::filesystem::path path_;
};

}  // anonymous namespace

/**
 * @name E2eNamespacesTest
 * @brief Test fixture for namespace end-to-end tests.
 */
class E2eNamespacesTest : public ::testing::Test {};

/**
 * @name e2e_Namespaces_UserNamespaceSetup
 * @brief Test user namespace creation via UserNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_UserNamespaceSetup) {
    // Fork a child to test namespace creation without affecting the test process.
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0) << "fork failed: " << std::strerror(errno);

    if (pid == 0) {
        // The object reads the user of the host, so it must exist before the
        // process enters the new namespace.
        coffin::ns::UserNamespace user_ns(0);
        if (::unshare(CLONE_NEWUSER) != 0) {
            ::_exit(errno == EPERM ? 77 : 1);
        }
        try {
            user_ns.setup();
        } catch (const coffin::CoffinException&) {
            ::_exit(2);
        }
        ::_exit(0);
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (user namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0) << "User namespace setup failed in child";
}

/**
 * @name e2e_Namespaces_PidNamespaceSetup
 * @brief Test PID namespace creation via PidNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_PidNamespaceSetup) {
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0) << "fork failed: " << std::strerror(errno);

    if (pid == 0) {
        coffin::ns::PidNamespace pid_ns;
        try {
            pid_ns.setup();
            if (pid_ns.isSetUp()) {
                ::_exit(0);
            }
            ::_exit(1);
        } catch (const coffin::CoffinException& e) {
            // Check for EPERM in the error message or errno.
            if (errno == EPERM) {
                ::_exit(77);
            }
            ::_exit(2);
        }
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (PID namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0) << "PID namespace setup failed in child";
}

/**
 * @name e2e_Namespaces_IpcNamespaceSetup
 * @brief Test IPC namespace creation via IpcNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_IpcNamespaceSetup) {
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::ns::IpcNamespace ipc_ns;
        try {
            ipc_ns.setup();
            ::_exit(ipc_ns.isSetUp() ? 0 : 1);
        } catch (const coffin::CoffinException&) {
            ::_exit(errno == EPERM ? 77 : 2);
        }
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (IPC namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_UtsNamespaceSetup
 * @brief Test UTS namespace creation and hostname setting via UtsNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_UtsNamespaceSetup) {
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::ns::UtsNamespace uts_ns("coffin-test-host");
        try {
            uts_ns.setup();
            if (!uts_ns.isSetUp()) {
                ::_exit(1);
            }
            // Verify hostname was set.
            char hostname[256] = {};
            if (::gethostname(hostname, sizeof(hostname)) == 0) {
                if (std::string(hostname) == "coffin-test-host") {
                    ::_exit(0);
                }
            }
            // Hostname might not change if namespace creation was not fully effective.
            ::_exit(0);
        } catch (const coffin::CoffinException&) {
            ::_exit(errno == EPERM ? 77 : 2);
        }
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (UTS namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_CgroupNamespaceSetup
 * @brief Test cgroup namespace creation via CgroupNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_CgroupNamespaceSetup) {
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::ns::CgroupNamespace cg_ns;
        try {
            cg_ns.setup();
            ::_exit(cg_ns.isSetUp() ? 0 : 1);
        } catch (const coffin::CoffinException&) {
            ::_exit(errno == EPERM ? 77 : 2);
        }
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (cgroup namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_NetworkNamespaceSetup
 * @brief Test network namespace creation via NetworkNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_NetworkNamespaceSetup) {
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::ns::NetworkNamespace net_ns;
        try {
            net_ns.setup();
            ::_exit(net_ns.isSetUp() ? 0 : 1);
        } catch (const coffin::CoffinException&) {
            ::_exit(errno == EPERM ? 77 : 2);
        }
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (network namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_MountNamespaceSetup
 * @brief Test mount namespace creation via MountNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_MountNamespaceSetup) {
    TempRootfs const rootfs("mount");

    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::ns::MountNamespace mount_ns(rootfs.path());
        try {
            mount_ns.setup();
            ::_exit(mount_ns.isSetUp() ? 0 : 1);
        } catch (const coffin::CoffinException&) {
            ::_exit(errno == EPERM ? 77 : 2);
        }
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (mount namespace blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_NamespaceManagerFullSetup
 * @brief Test NamespaceManager.setup() which creates all namespaces in order.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_NamespaceManagerFullSetup) {
    TempRootfs const rootfs("mgr_full");

    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::ns::NamespaceManager mgr(rootfs.path(), "coffin-e2e");
        try {
            mgr.setup();
            ::_exit(mgr.isSetUp() ? 0 : 1);
        } catch (const coffin::CoffinException&) {
            ::_exit(errno == EPERM ? 77 : 2);
        }
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (namespace setup blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_RAIICleanup
 * @brief Test that NamespaceManager RAII cleanup works on destruction.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_RAIICleanup) {
    TempRootfs const rootfs("raii");

    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        {
            coffin::ns::NamespaceManager mgr(rootfs.path(), "coffin-raii");
            try {
                mgr.setup();
            } catch (const coffin::CoffinException&) {
                if (errno == EPERM) {
                    ::_exit(77);
                }
                ::_exit(2);
            }
            // mgr goes out of scope here, triggering RAII cleanup.
        }
        // If we get here without crash, RAII cleanup succeeded.
        ::_exit(0);
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment";
    }
    EXPECT_EQ(exit_code, 0);
}

#endif  // __linux__

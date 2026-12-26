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

#include <string>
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
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <array>
#include <cerrno>
#include <cstddef>
#include <cstring>
#include <filesystem>
#include <sched.h>
#include <unistd.h>

namespace {

/// @brief Size in bytes of the longest host name of Linux, with its end.
constexpr std::size_t kHostNameSize = 65;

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
    const int exit_code = coffin::test::runInChild([&]() -> int {
        // The object reads the user of the host, so it must exist before the
        // process enters the new namespace.
        const coffin::ns::UserNamespace user_ns(0);
        if (::unshare(CLONE_NEWUSER) != 0) {
            return errno == EPERM ? coffin::test::kNotPermitted : 1;
        }
        user_ns.setup();
        return 0;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (user namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0) << "User namespace setup failed in child";
}

/**
 * @name e2e_Namespaces_PidNamespaceSetup
 * @brief Test PID namespace creation via PidNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_PidNamespaceSetup) {
    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::ns::PidNamespace pid_ns;
        pid_ns.setup();
        if (pid_ns.isSetUp()) {
            return 0;
        }
        return 1;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (PID namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0) << "PID namespace setup failed in child";
}

/**
 * @name e2e_Namespaces_IpcNamespaceSetup
 * @brief Test IPC namespace creation via IpcNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_IpcNamespaceSetup) {
    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::ns::IpcNamespace ipc_ns;
        ipc_ns.setup();
        return ipc_ns.isSetUp() ? 0 : 1;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (IPC namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_UtsNamespaceSetup
 * @brief Test UTS namespace creation and hostname setting via UtsNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_UtsNamespaceSetup) {
    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::ns::UtsNamespace uts_ns("coffin-test-host");
        uts_ns.setup();
        if (!uts_ns.isSetUp()) {
            return 1;
        }
        std::array<char, kHostNameSize> hostname{};
        if (::gethostname(hostname.data(), hostname.size()) != 0) {
            return 2;
        }
        return std::string(hostname.data()) == "coffin-test-host" ? 0 : 3;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (UTS namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_CgroupNamespaceSetup
 * @brief Test cgroup namespace creation via CgroupNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_CgroupNamespaceSetup) {
    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::ns::CgroupNamespace cg_ns;
        cg_ns.setup();
        return cg_ns.isSetUp() ? 0 : 1;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (cgroup namespace unshare blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_NetworkNamespaceSetup
 * @brief Test network namespace creation via NetworkNamespace.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_NetworkNamespaceSetup) {
    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::ns::NetworkNamespace net_ns;
        net_ns.setup();
        return net_ns.isSetUp() ? 0 : 1;
    });
    if (exit_code == coffin::test::kNotPermitted) {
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

    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::ns::MountNamespace mount_ns(rootfs.path());
        mount_ns.setup();
        return mount_ns.isSetUp() ? 0 : 1;
    });
    if (exit_code == coffin::test::kNotPermitted) {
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

    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::ns::NamespaceManager mgr(rootfs.path(), "coffin-e2e");
        mgr.setup();
        return mgr.isSetUp() ? 0 : 1;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: /proc needs a process in the new PID namespace (#13), or no privileges";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_Namespaces_RAIICleanup
 * @brief Test that NamespaceManager RAII cleanup works on destruction.
 */
TEST_F(E2eNamespacesTest, e2e_Namespaces_RAIICleanup) {
    TempRootfs const rootfs("raii");

    const int exit_code = coffin::test::runInChild([&]() -> int {
        {
            coffin::ns::NamespaceManager mgr(rootfs.path(), "coffin-raii");
            try {
                mgr.setup();
            } catch (const coffin::CoffinException&) {
                if (errno == EPERM) {
                    return coffin::test::kNotPermitted;
                }
                return 2;
            }
            // mgr goes out of scope here, triggering RAII cleanup.
        }
        // If we get here without crash, RAII cleanup succeeded.
        return 0;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment";
    }
    EXPECT_EQ(exit_code, 0);
}

#endif  // __linux__

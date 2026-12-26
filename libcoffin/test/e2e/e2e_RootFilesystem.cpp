/**
 * @file e2e_RootFilesystem.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for pivot_root and mount operations.
 *
 * Tests rootfs directory structure creation, pivot_root, /proc /dev /tmp
 * mounting, and bind mounts. Operations requiring namespace privileges
 * are skipped in unprivileged Docker environments.
 */

#include <string>
#ifdef __linux__

#include "coffin/ns/MountNamespace.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <cerrno>
#include <filesystem>
#include <fstream>
#include <sched.h>
#include <sys/mount.h>

namespace {

/**
 * @name TempRootfs
 * @brief RAII helper that creates and cleans up a temporary rootfs directory.
 */
class TempRootfs {
public:
    explicit TempRootfs(const std::string& suffix)
        : path_(std::filesystem::temp_directory_path() / ("coffin_e2e_rfs_" + suffix)) {
        std::filesystem::remove_all(path_);
        std::filesystem::create_directories(path_);
        std::filesystem::create_directories(path_ / "proc");
        std::filesystem::create_directories(path_ / "dev");
        std::filesystem::create_directories(path_ / "tmp");
        std::filesystem::create_directories(path_ / "mnt");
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
 * @name E2eRootFilesystemTest
 * @brief Test fixture for root filesystem end-to-end tests.
 */
class E2eRootFilesystemTest : public ::testing::Test {};

/**
 * @name e2e_RootFilesystem_RootfsDirectoryStructure
 * @brief Verify that a rootfs directory structure is created correctly.
 */
TEST_F(E2eRootFilesystemTest, e2e_RootFilesystem_RootfsDirectoryStructure) {
    TempRootfs const rootfs("structure");

    EXPECT_TRUE(std::filesystem::is_directory(rootfs.path()));
    EXPECT_TRUE(std::filesystem::is_directory(rootfs.path() / "proc"));
    EXPECT_TRUE(std::filesystem::is_directory(rootfs.path() / "dev"));
    EXPECT_TRUE(std::filesystem::is_directory(rootfs.path() / "tmp"));
}

/**
 * @name e2e_RootFilesystem_PivotRoot
 * @brief Test pivot_root changes the root filesystem.
 */
TEST_F(E2eRootFilesystemTest, e2e_RootFilesystem_PivotRoot) {
    TempRootfs const rootfs("pivot");

    const int exit_code = coffin::test::runInChild([&]() -> int {
        // Need mount namespace for pivot_root.
        if (::unshare(CLONE_NEWNS) != 0) {
            return errno == EPERM ? coffin::test::kNotPermitted : 1;
        }
        if (::mount(nullptr, "/", nullptr, MS_REC | MS_PRIVATE, nullptr) != 0) {
            return 1;
        }
        // pivot_root requires the new root to be a mount point.
        // Bind-mount it onto itself first.
        if (::mount(rootfs.path().c_str(), rootfs.path().c_str(), nullptr, MS_BIND | MS_REC, nullptr) != 0) {
            return errno == EPERM ? coffin::test::kNotPermitted : 3;
        }
        coffin::ns::MountNamespace::pivotRoot(rootfs.path());
        return 0;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (pivot_root blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_RootFilesystem_MountProc
 * @brief Test mounting /proc inside the new root.
 */
TEST_F(E2eRootFilesystemTest, e2e_RootFilesystem_MountProc) {
    TempRootfs const rootfs("proc");

    const int exit_code = coffin::test::runInChild([&]() -> int {
        if (::unshare(CLONE_NEWNS) != 0) {
            return errno == EPERM ? coffin::test::kNotPermitted : 1;
        }
        coffin::ns::MountNamespace::mountProc(rootfs.path());
        // Verify /proc was mounted.
        auto proc_path = rootfs.path() / "proc" / "self";
        return std::filesystem::exists(proc_path) ? 0 : 3;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (mount blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_RootFilesystem_MountDev
 * @brief Test creating minimal /dev (null, zero, random, urandom).
 */
TEST_F(E2eRootFilesystemTest, e2e_RootFilesystem_MountDev) {
    TempRootfs const rootfs("dev");

    const int exit_code = coffin::test::runInChild([&]() -> int {
        if (::unshare(CLONE_NEWNS) != 0) {
            return errno == EPERM ? coffin::test::kNotPermitted : 1;
        }
        coffin::ns::MountNamespace::mountDev(rootfs.path());
        return 0;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (dev mount blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_RootFilesystem_MountTmp
 * @brief Test mounting tmpfs on /tmp inside the new root.
 */
TEST_F(E2eRootFilesystemTest, e2e_RootFilesystem_MountTmp) {
    TempRootfs const rootfs("tmp");

    const int exit_code = coffin::test::runInChild([&]() -> int {
        if (::unshare(CLONE_NEWNS) != 0) {
            return errno == EPERM ? coffin::test::kNotPermitted : 1;
        }
        coffin::ns::MountNamespace::mountTmp(rootfs.path());
        return 0;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (tmpfs mount blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_RootFilesystem_BindMounts
 * @brief Test bind mount setup through MountNamespace.
 */
TEST_F(E2eRootFilesystemTest, e2e_RootFilesystem_BindMounts) {
    TempRootfs const rootfs("bind");

    // Create a source directory with a file for bind mounting.
    auto bind_src = std::filesystem::temp_directory_path() / "coffin_e2e_bind_src";
    std::filesystem::remove_all(bind_src);
    std::filesystem::create_directories(bind_src);
    std::ofstream(bind_src / "testfile") << "bind-mount-data";

    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::ns::MountNamespace mount_ns(rootfs.path());
        mount_ns.addBindMount({.source = bind_src, .target = "mnt", .read_only = true});
        mount_ns.setup();
        return mount_ns.isSetUp() ? 0 : 1;
    });
    std::filesystem::remove_all(bind_src);

    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (bind mount blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_RootFilesystem_FullMountNamespaceSetup
 * @brief Test complete MountNamespace setup (pivot_root + all mounts).
 */
TEST_F(E2eRootFilesystemTest, e2e_RootFilesystem_FullMountNamespaceSetup) {
    TempRootfs const rootfs("full");

    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::ns::MountNamespace mount_ns(rootfs.path());
        mount_ns.setup();
        if (!mount_ns.isSetUp()) {
            return 1;
        }
        return 0;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (mount namespace setup blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

#endif  // __linux__

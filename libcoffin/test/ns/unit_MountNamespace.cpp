/**
 * @file unit_MountNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/MountNamespace.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <cerrno>
#include <filesystem>
#include <sched.h>
#include <sys/mount.h>

namespace {

/**
 * @name isolate
 * @brief Give the process its own mount namespace, if it has the privilege.
 *
 * Without this, a test that runs as root would change the mounts of the whole
 * system. A process without the privilege cannot mount, so it needs nothing.
 *
 * @throws coffin::SystemException if the mounts cannot be made private.
 */
void isolate() {
    if (::unshare(CLONE_NEWNS) == 0 && ::mount(nullptr, "/", nullptr, MS_REC | MS_PRIVATE, nullptr) != 0) {
        throw coffin::SystemException("cannot make the mounts private", errno);
    }
}

/**
 * @name expectedResult
 * @brief Return the result of a correct mount operation in this environment.
 * @return 0 if a child process can have its own mount namespace.
 */
int expectedResult() {
    return coffin::test::runInChild([] { return ::unshare(CLONE_NEWNS) == 0 ? 0 : coffin::test::kNotPermitted; });
}

}  // anonymous namespace

/**
 * @name unit_MountNamespace_Construction
 * @brief Verify that MountNamespace stores the rootfs path and starts not set up.
 */
TEST(MountNamespaceTest, unit_MountNamespace_Construction) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_rootfs";
    coffin::ns::MountNamespace const name_space(rootfs);

    EXPECT_EQ(name_space.rootfs(), rootfs);
    EXPECT_FALSE(name_space.isSetUp());
}

/**
 * @name unit_MountNamespace_AddBindMount
 * @brief Verify that bind mounts can be added before setup.
 */
TEST(MountNamespaceTest, unit_MountNamespace_AddBindMount) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_rootfs2";
    coffin::ns::MountNamespace name_space(rootfs);

    // Should not throw.
    EXPECT_NO_THROW(name_space.addBindMount({.source = "/tmp", .target = "/mnt/host_tmp", .read_only = true}));
    EXPECT_NO_THROW(name_space.addBindMount({.source = "/var", .target = "/mnt/host_var", .read_only = false}));
}

/**
 * @name unit_MountNamespace_Setup
 * @brief Verify that setup() succeeds with privileges and throws without them.
 */
TEST(MountNamespaceTest, unit_MountNamespace_Setup) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_rootfs3";
    std::filesystem::create_directories(rootfs);

    const int result = coffin::test::runInChild([&rootfs] {
        isolate();
        coffin::ns::MountNamespace name_space(rootfs);
        name_space.setup();
        return name_space.isSetUp() ? 0 : 1;
    });
    EXPECT_EQ(result, expectedResult());

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_MountProc
 * @brief Verify that mountProc() succeeds with privileges and throws without them.
 */
TEST(MountNamespaceTest, unit_MountNamespace_MountProc) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_proc";
    std::filesystem::create_directories(rootfs);

    const int result = coffin::test::runInChild([&rootfs] {
        isolate();
        coffin::ns::MountNamespace::mountProc(rootfs);
        return 0;
    });
    EXPECT_EQ(result, expectedResult());

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_MountDev
 * @brief Verify that mountDev() succeeds with privileges and throws without them.
 */
TEST(MountNamespaceTest, unit_MountNamespace_MountDev) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_dev";
    std::filesystem::create_directories(rootfs);

    const int result = coffin::test::runInChild([&rootfs] {
        isolate();
        coffin::ns::MountNamespace::mountDev(rootfs);
        return 0;
    });
    EXPECT_EQ(result, expectedResult());

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_MountTmp
 * @brief Verify that mountTmp() succeeds with privileges and throws without them.
 */
TEST(MountNamespaceTest, unit_MountNamespace_MountTmp) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_tmp";
    std::filesystem::create_directories(rootfs);

    const int result = coffin::test::runInChild([&rootfs] {
        isolate();
        coffin::ns::MountNamespace::mountTmp(rootfs);
        return 0;
    });
    EXPECT_EQ(result, expectedResult());

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_PivotRootNeedsMountPoint
 * @brief Verify that pivotRoot() throws if the new root is not a mount point.
 */
TEST(MountNamespaceTest, unit_MountNamespace_PivotRootNeedsMountPoint) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_pivot";
    std::filesystem::create_directories(rootfs);

    const int result = coffin::test::runInChild([&rootfs] {
        isolate();
        coffin::ns::MountNamespace::pivotRoot(rootfs);
        return 0;
    });
    EXPECT_NE(result, 0);

    std::filesystem::remove_all(rootfs);
}

#endif  // __linux__

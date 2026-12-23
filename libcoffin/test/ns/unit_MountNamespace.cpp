/**
 * @file unit_MountNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/MountNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <gtest/gtest.h>
#include <filesystem>

/**
 * @name unit_MountNamespace_Construction
 * @brief Verify that MountNamespace stores the rootfs path and starts not set up.
 */
TEST(MountNamespaceTest, unit_MountNamespace_Construction) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_rootfs";
    coffin::ns::MountNamespace ns(rootfs);

    EXPECT_EQ(ns.rootfs(), rootfs);
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_MountNamespace_AddBindMount
 * @brief Verify that bind mounts can be added before setup.
 */
TEST(MountNamespaceTest, unit_MountNamespace_AddBindMount) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_rootfs2";
    coffin::ns::MountNamespace ns(rootfs);

    // Should not throw.
    EXPECT_NO_THROW(ns.addBindMount("/tmp", "/mnt/host_tmp", true));
    EXPECT_NO_THROW(ns.addBindMount("/var", "/mnt/host_var", false));
}

/**
 * @name unit_MountNamespace_SetupWithoutPrivileges
 * @brief Verify that setup() fails gracefully without mount privileges.
 *
 * In an unprivileged Docker container, mount operations will fail with
 * EPERM. This test verifies the error is reported as a CoffinException.
 */
TEST(MountNamespaceTest, unit_MountNamespace_SetupWithoutPrivileges) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_rootfs3";
    std::filesystem::create_directories(rootfs);

    coffin::ns::MountNamespace ns(rootfs);

    // Setup will likely fail due to insufficient privileges in Docker.
    // We just verify it throws CoffinException rather than crashing.
    try {
        ns.setup();
        // If it succeeds (running as root), it should be set up.
        EXPECT_TRUE(ns.isSetUp());
    } catch (const coffin::CoffinException&) {
        // Expected in unprivileged environments.
        EXPECT_FALSE(ns.isSetUp());
    }

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_MountProcWithoutPrivileges
 * @brief Verify that mountProc fails gracefully without privileges.
 */
TEST(MountNamespaceTest, unit_MountNamespace_MountProcWithoutPrivileges) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_proc";
    std::filesystem::create_directories(rootfs);

    try {
        coffin::ns::MountNamespace::mountProc(rootfs);
        // If it succeeds, clean up.
    } catch (const coffin::CoffinException&) {
        // Expected in unprivileged environments.
    }

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_MountDevWithoutPrivileges
 * @brief Verify that mountDev fails gracefully without privileges.
 */
TEST(MountNamespaceTest, unit_MountNamespace_MountDevWithoutPrivileges) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_dev";
    std::filesystem::create_directories(rootfs);

    try {
        coffin::ns::MountNamespace::mountDev(rootfs);
    } catch (const coffin::CoffinException&) {
        // Expected in unprivileged environments.
    }

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_MountTmpWithoutPrivileges
 * @brief Verify that mountTmp fails gracefully without privileges.
 */
TEST(MountNamespaceTest, unit_MountNamespace_MountTmpWithoutPrivileges) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_tmp";
    std::filesystem::create_directories(rootfs);

    try {
        coffin::ns::MountNamespace::mountTmp(rootfs);
    } catch (const coffin::CoffinException&) {
        // Expected in unprivileged environments.
    }

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_PivotRootWithoutPrivileges
 * @brief Verify that pivotRoot fails gracefully without privileges.
 */
TEST(MountNamespaceTest, unit_MountNamespace_PivotRootWithoutPrivileges) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_pivot";
    std::filesystem::create_directories(rootfs);

    try {
        coffin::ns::MountNamespace::pivotRoot(rootfs);
    } catch (const coffin::CoffinException&) {
        // Expected in unprivileged environments.
    }

    std::filesystem::remove_all(rootfs);
}

#endif // __linux__

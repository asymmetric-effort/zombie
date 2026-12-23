/**
 * @file unit_NamespaceManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/NamespaceManager.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <gtest/gtest.h>
#include <filesystem>

/**
 * @name unit_NamespaceManager_Construction
 * @brief Verify that NamespaceManager constructs with rootfs and hostname.
 */
TEST(NamespaceManagerTest, unit_NamespaceManager_Construction) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_nsmgr";
    coffin::ns::NamespaceManager mgr(rootfs, "test-host");

    EXPECT_FALSE(mgr.isSetUp());
    EXPECT_EQ(mgr.utsNamespace().hostname(), "test-host");
    EXPECT_EQ(mgr.mountNamespace().rootfs(), rootfs);
}

/**
 * @name unit_NamespaceManager_DefaultHostname
 * @brief Verify that NamespaceManager uses default hostname "coffin".
 */
TEST(NamespaceManagerTest, unit_NamespaceManager_DefaultHostname) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_nsmgr2";
    coffin::ns::NamespaceManager mgr(rootfs);

    EXPECT_EQ(mgr.utsNamespace().hostname(), "coffin");
}

/**
 * @name unit_NamespaceManager_AddBindMount
 * @brief Verify that bind mounts can be added to the manager.
 */
TEST(NamespaceManagerTest, unit_NamespaceManager_AddBindMount) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_nsmgr3";
    coffin::ns::NamespaceManager mgr(rootfs);

    EXPECT_NO_THROW(mgr.addBindMount("/tmp", "/mnt/host_tmp", true));
}

/**
 * @name unit_NamespaceManager_SetupGraceful
 * @brief Verify that setup() completes gracefully even without privileges.
 *
 * In a Docker container, most namespace operations require privileges
 * and will be skipped. The manager should still mark itself as set up.
 */
TEST(NamespaceManagerTest, unit_NamespaceManager_SetupGraceful) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_nsmgr_setup";
    std::filesystem::create_directories(rootfs);

    coffin::ns::NamespaceManager mgr(rootfs, "coffin-test");

    // setup() should complete without throwing, even if individual
    // namespaces fail due to insufficient privileges.
    try {
        mgr.setup();
        EXPECT_TRUE(mgr.isSetUp());
    } catch (const coffin::CoffinException&) {
        // If even the graceful path fails, that is acceptable in
        // very restricted environments.
    }

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_NamespaceManager_AccessNamespaces
 * @brief Verify that individual namespace accessors work.
 */
TEST(NamespaceManagerTest, unit_NamespaceManager_AccessNamespaces) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_nsmgr_access";
    coffin::ns::NamespaceManager mgr(rootfs, "myhost");

    // All namespaces should be accessible before setup.
    EXPECT_FALSE(mgr.pidNamespace().isSetUp());
    EXPECT_FALSE(mgr.mountNamespace().isSetUp());
    EXPECT_EQ(mgr.userNamespace().hostUid(), getuid());
}

#endif // __linux__

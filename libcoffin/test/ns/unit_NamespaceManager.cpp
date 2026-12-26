/**
 * @file unit_NamespaceManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <stdlib.h>
#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/ns/NamespaceManager.h"

#include <filesystem>
#include <gtest/gtest.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>

/**
 * @name unit_NamespaceManager_Construction
 * @brief Verify that NamespaceManager constructs with rootfs and hostname.
 */
TEST(NamespaceManagerTest, unit_NamespaceManager_Construction) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_nsmgr";
    coffin::ns::NamespaceManager const mgr(rootfs, "test-host");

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
    coffin::ns::NamespaceManager const mgr(rootfs);

    EXPECT_EQ(mgr.utsNamespace().hostname(), "coffin");
}

/**
 * @name unit_NamespaceManager_AddBindMount
 * @brief Verify that bind mounts can be added to the manager.
 */
TEST(NamespaceManagerTest, unit_NamespaceManager_AddBindMount) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_nsmgr3";
    coffin::ns::NamespaceManager mgr(rootfs);

    EXPECT_NO_THROW(mgr.addBindMount({.source = "/tmp", .target = "/mnt/host_tmp", .read_only = true}));
}

/**
 * @name unit_NamespaceManager_SetupFailsClosed
 * @brief Verify that setup() reports a failure and does not hide it.
 *
 * The root filesystem does not exist, so the setup fails with and without
 * privileges. It runs in a child process, because it changes the namespaces of
 * its process.
 */
TEST(NamespaceManagerTest, unit_NamespaceManager_SetupFailsClosed) {
    const pid_t pid = ::fork();
    ASSERT_GE(pid, 0);
    if (pid == 0) {
        coffin::ns::NamespaceManager mgr("/nonexistent/coffin-rootfs", "coffin-test");
        try {
            mgr.setup();
        } catch (const coffin::CoffinException&) {
            ::_exit(mgr.isSetUp() ? 2 : 0);
        }
        ::_exit(1);
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));
    EXPECT_EQ(WEXITSTATUS(status), 0) << "1: setup() did not throw, 2: isSetUp() is true after a failure";
}

/**
 * @name unit_NamespaceManager_AccessNamespaces
 * @brief Verify that individual namespace accessors work.
 */
TEST(NamespaceManagerTest, unit_NamespaceManager_AccessNamespaces) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_nsmgr_access";
    coffin::ns::NamespaceManager const mgr(rootfs, "myhost");

    // All namespaces should be accessible before setup.
    EXPECT_FALSE(mgr.pidNamespace().isSetUp());
    EXPECT_FALSE(mgr.mountNamespace().isSetUp());
    EXPECT_EQ(mgr.userNamespace().hostUid(), getuid());
}

#endif  // __linux__

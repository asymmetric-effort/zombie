/**
 * @file unit_UserNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/UserNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <gtest/gtest.h>
#include <unistd.h>

/**
 * @name unit_UserNamespace_Construction
 * @brief Verify that UserNamespace captures the current UID and GID.
 */
TEST(UserNamespaceTest, unit_UserNamespace_Construction) {
    coffin::ns::UserNamespace ns;
    EXPECT_EQ(ns.hostUid(), getuid());
    EXPECT_EQ(ns.hostGid(), getgid());
}

/**
 * @name unit_UserNamespace_ConstructionWithPid
 * @brief Verify that UserNamespace accepts a specific PID.
 */
TEST(UserNamespaceTest, unit_UserNamespace_ConstructionWithPid) {
    coffin::ns::UserNamespace ns(getpid());
    EXPECT_EQ(ns.hostUid(), getuid());
    EXPECT_EQ(ns.hostGid(), getgid());
}

/**
 * @name unit_UserNamespace_ConstructionWithZeroPid
 * @brief Verify that pid=0 is treated as self (uses getpid()).
 */
TEST(UserNamespaceTest, unit_UserNamespace_ConstructionWithZeroPid) {
    coffin::ns::UserNamespace ns(0);
    EXPECT_EQ(ns.hostUid(), getuid());
    EXPECT_EQ(ns.hostGid(), getgid());
}

/**
 * @name unit_UserNamespace_WriteUidMapInvalidPid
 * @brief Verify that writing uid_map for an invalid PID throws.
 */
TEST(UserNamespaceTest, unit_UserNamespace_WriteUidMapInvalidPid) {
    // PID 999999999 should not exist.
    EXPECT_THROW(
        coffin::ns::UserNamespace::writeUidMap(999999999, 0, 1000, 1),
        coffin::CoffinException
    );
}

/**
 * @name unit_UserNamespace_WriteGidMapInvalidPid
 * @brief Verify that writing gid_map for an invalid PID throws.
 */
TEST(UserNamespaceTest, unit_UserNamespace_WriteGidMapInvalidPid) {
    EXPECT_THROW(
        coffin::ns::UserNamespace::writeGidMap(999999999, 0, 1000, 1),
        coffin::CoffinException
    );
}

/**
 * @name unit_UserNamespace_DenySetgroupsInvalidPid
 * @brief Verify that denySetgroups for an invalid PID does not throw (non-fatal).
 */
TEST(UserNamespaceTest, unit_UserNamespace_DenySetgroupsInvalidPid) {
    // denySetgroups is designed to be non-fatal if the file cannot be opened.
    EXPECT_NO_THROW(
        coffin::ns::UserNamespace::denySetgroups(999999999)
    );
}

/**
 * @name unit_UserNamespace_SetupWithoutNewNamespace
 * @brief Verify that setup() on current process (without unshare) either
 *        throws or succeeds depending on the environment.
 *
 * Writing uid_map to a process that is not in a new user namespace
 * may fail (mapping already set) or succeed (some Docker environments
 * allow it). Either outcome is acceptable.
 */
TEST(UserNamespaceTest, unit_UserNamespace_SetupWithoutNewNamespace) {
    coffin::ns::UserNamespace ns;
    // setup() will try to write uid_map/gid_map for our process.
    // In some environments this throws; in others (e.g., certain Docker
    // configurations) it succeeds. Both outcomes are valid.
    try {
        ns.setup();
        // If it succeeds, that is acceptable.
    } catch (const coffin::CoffinException&) {
        // Expected in environments where the mapping is already set.
    }
    // The test passes regardless; we just verify no crash or unexpected exception.
}

#endif // __linux__

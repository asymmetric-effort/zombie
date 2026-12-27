/**
 * @file unit_UserNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/ns/UserNamespace.h"

#include <gtest/gtest.h>

#include <unistd.h>

/**
 * @name unit_UserNamespace_Construction
 * @brief Verify that UserNamespace captures the current UID and GID.
 */
TEST(UserNamespaceTest, unit_UserNamespace_Construction) {
    coffin::ns::UserNamespace const name_space;
    EXPECT_EQ(name_space.hostUid(), getuid());
    EXPECT_EQ(name_space.hostGid(), getgid());
}

/**
 * @name unit_UserNamespace_ConstructionWithPid
 * @brief Verify that UserNamespace accepts a specific PID.
 */
TEST(UserNamespaceTest, unit_UserNamespace_ConstructionWithPid) {
    coffin::ns::UserNamespace const name_space(getpid());
    EXPECT_EQ(name_space.hostUid(), getuid());
    EXPECT_EQ(name_space.hostGid(), getgid());
}

/**
 * @name unit_UserNamespace_ConstructionWithZeroPid
 * @brief Verify that pid=0 is treated as self (uses getpid()).
 */
TEST(UserNamespaceTest, unit_UserNamespace_ConstructionWithZeroPid) {
    coffin::ns::UserNamespace const name_space(0);
    EXPECT_EQ(name_space.hostUid(), getuid());
    EXPECT_EQ(name_space.hostGid(), getgid());
}

/**
 * @name unit_UserNamespace_WriteUidMapInvalidPid
 * @brief Verify that writing uid_map for an invalid PID throws.
 */
TEST(UserNamespaceTest, unit_UserNamespace_WriteUidMapInvalidPid) {
    // PID 999999999 should not exist.
    EXPECT_THROW(coffin::ns::UserNamespace::writeUidMap(999999999, {.container_id = 0, .host_id = 1000, .count = 1}),
                 coffin::CoffinException);
}

/**
 * @name unit_UserNamespace_WriteGidMapInvalidPid
 * @brief Verify that writing gid_map for an invalid PID throws.
 */
TEST(UserNamespaceTest, unit_UserNamespace_WriteGidMapInvalidPid) {
    EXPECT_THROW(coffin::ns::UserNamespace::writeGidMap(999999999, {.container_id = 0, .host_id = 1000, .count = 1}),
                 coffin::CoffinException);
}

/**
 * @name unit_UserNamespace_DenySetgroupsInvalidPid
 * @brief Verify that denySetgroups for an invalid PID does not throw (non-fatal).
 */
TEST(UserNamespaceTest, unit_UserNamespace_DenySetgroupsInvalidPid) {
    // denySetgroups is designed to be non-fatal if the file cannot be opened.
    EXPECT_NO_THROW(coffin::ns::UserNamespace::denySetgroups(999999999));
}

/**
 * @name unit_UserNamespace_SetupWithoutNewNamespace
 * @brief Verify that setup() reports a mapping that the kernel refuses.
 *
 * The test process is not in a new user namespace, so its mapping is already
 * set. The kernel permits only one write.
 */
TEST(UserNamespaceTest, unit_UserNamespace_SetupWithoutNewNamespace) {
    coffin::ns::UserNamespace const name_space;
    EXPECT_THROW(name_space.setup(), coffin::CoffinException);
}

#endif  // __linux__

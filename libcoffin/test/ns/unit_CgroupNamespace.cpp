/**
 * @file unit_CgroupNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/CgroupNamespace.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <sched.h>

/**
 * @name unit_CgroupNamespace_InitialState
 * @brief Verify that CgroupNamespace starts as not set up.
 */
TEST(CgroupNamespaceTest, unit_CgroupNamespace_InitialState) {
    coffin::ns::CgroupNamespace const name_space;
    EXPECT_FALSE(name_space.isSetUp());
}

/**
 * @name unit_CgroupNamespace_Setup
 * @brief Verify that setup() succeeds if the kernel permits it, and throws if not.
 *
 * It runs in a child process, because it changes the namespaces of its process.
 */
TEST(CgroupNamespaceTest, unit_CgroupNamespace_Setup) {
    const int expected =
        coffin::test::runInChild([] { return ::unshare(CLONE_NEWCGROUP) == 0 ? 0 : coffin::test::kNotPermitted; });
    const int actual = coffin::test::runInChild([] {
        coffin::ns::CgroupNamespace name_space;
        name_space.setup();
        return name_space.isSetUp() ? 0 : 1;
    });
    EXPECT_EQ(actual, expected);
}

#endif  // __linux__

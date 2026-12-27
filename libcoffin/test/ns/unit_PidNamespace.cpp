/**
 * @file unit_PidNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/PidNamespace.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <sched.h>

/**
 * @name unit_PidNamespace_InitialState
 * @brief Verify that PidNamespace starts as not set up.
 */
TEST(PidNamespaceTest, unit_PidNamespace_InitialState) {
    coffin::ns::PidNamespace const name_space;
    EXPECT_FALSE(name_space.isSetUp());
}

/**
 * @name unit_PidNamespace_Setup
 * @brief Verify that setup() succeeds if the kernel permits it, and throws if not.
 *
 * It runs in a child process, because it changes the namespaces of its process.
 */
TEST(PidNamespaceTest, unit_PidNamespace_Setup) {
    const int expected =
        coffin::test::runInChild([] { return ::unshare(CLONE_NEWPID) == 0 ? 0 : coffin::test::kNotPermitted; });
    const int actual = coffin::test::runInChild([] {
        coffin::ns::PidNamespace name_space;
        name_space.setup();
        return name_space.isSetUp() ? 0 : 1;
    });
    EXPECT_EQ(actual, expected);
}

#endif  // __linux__

/**
 * @file unit_NetworkNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/NetworkNamespace.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <sched.h>

/**
 * @name unit_NetworkNamespace_InitialState
 * @brief Verify that NetworkNamespace starts as not set up.
 */
TEST(NetworkNamespaceTest, unit_NetworkNamespace_InitialState) {
    coffin::ns::NetworkNamespace const name_space;
    EXPECT_FALSE(name_space.isSetUp());
}

/**
 * @name unit_NetworkNamespace_Setup
 * @brief Verify that setup() succeeds if the kernel permits it, and throws if not.
 *
 * It runs in a child process, because it changes the namespaces of its process.
 */
TEST(NetworkNamespaceTest, unit_NetworkNamespace_Setup) {
    const int expected =
        coffin::test::runInChild([] { return ::unshare(CLONE_NEWNET) == 0 ? 0 : coffin::test::kNotPermitted; });
    const int actual = coffin::test::runInChild([] {
        coffin::ns::NetworkNamespace name_space;
        name_space.setup();
        return name_space.isSetUp() ? 0 : 1;
    });
    EXPECT_EQ(actual, expected);
}

#endif  // __linux__

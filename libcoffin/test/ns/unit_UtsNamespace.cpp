/**
 * @file unit_UtsNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/UtsNamespace.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <sched.h>

/**
 * @name unit_UtsNamespace_DefaultHostname
 * @brief Verify that UtsNamespace defaults to an empty hostname.
 */
TEST(UtsNamespaceTest, unit_UtsNamespace_DefaultHostname) {
    coffin::ns::UtsNamespace const name_space;
    EXPECT_TRUE(name_space.hostname().empty());
    EXPECT_FALSE(name_space.isSetUp());
}

/**
 * @name unit_UtsNamespace_CustomHostname
 * @brief Verify that UtsNamespace stores the custom hostname.
 */
TEST(UtsNamespaceTest, unit_UtsNamespace_CustomHostname) {
    coffin::ns::UtsNamespace const name_space("test-container");
    EXPECT_EQ(name_space.hostname(), "test-container");
    EXPECT_FALSE(name_space.isSetUp());
}

/**
 * @name unit_UtsNamespace_Setup
 * @brief Verify that setup() succeeds if the kernel permits it, and throws if not.
 *
 * It runs in a child process, because it changes the namespaces of its process.
 */
TEST(UtsNamespaceTest, unit_UtsNamespace_Setup) {
    const int expected =
        coffin::test::runInChild([] { return ::unshare(CLONE_NEWUTS) == 0 ? 0 : coffin::test::kNotPermitted; });
    const int actual = coffin::test::runInChild([] {
        coffin::ns::UtsNamespace name_space("coffin-test");
        name_space.setup();
        return name_space.isSetUp() ? 0 : 1;
    });
    EXPECT_EQ(actual, expected);
}

#endif  // __linux__

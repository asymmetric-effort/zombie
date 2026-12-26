/**
 * @file unit_UtsNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/ns/UtsNamespace.h"

#include <gtest/gtest.h>
#include <sched.h>
#include <unistd.h>

/**
 * @name unit_UtsNamespace_DefaultHostname
 * @brief Verify that UtsNamespace defaults to an empty hostname.
 */
TEST(UtsNamespaceTest, unit_UtsNamespace_DefaultHostname) {
    coffin::ns::UtsNamespace const ns;
    EXPECT_TRUE(ns.hostname().empty());
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_UtsNamespace_CustomHostname
 * @brief Verify that UtsNamespace stores the custom hostname.
 */
TEST(UtsNamespaceTest, unit_UtsNamespace_CustomHostname) {
    coffin::ns::UtsNamespace const ns("test-container");
    EXPECT_EQ(ns.hostname(), "test-container");
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_UtsNamespace_Setup
 * @brief Verify that setup() succeeds if the kernel permits it, and throws if not.
 *
 * It runs in a child process, because it changes the namespaces of its process.
 */
TEST(UtsNamespaceTest, unit_UtsNamespace_Setup) {
    EXPECT_EXIT(
        {
            const bool permitted = ::unshare(CLONE_NEWUTS) == 0;
            coffin::ns::UtsNamespace ns("coffin-test");
            bool succeeded = true;
            try {
                ns.setup();
            } catch (const coffin::CoffinException&) {
                succeeded = false;
            }
            ::_exit(succeeded == permitted && ns.isSetUp() == permitted ? 0 : 1);
        },
        ::testing::ExitedWithCode(0), "");
}

#endif  // __linux__

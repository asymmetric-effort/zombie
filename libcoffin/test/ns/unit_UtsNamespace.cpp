/**
 * @file unit_UtsNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/UtsNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <gtest/gtest.h>

/**
 * @name unit_UtsNamespace_DefaultHostname
 * @brief Verify that UtsNamespace defaults to an empty hostname.
 */
TEST(UtsNamespaceTest, unit_UtsNamespace_DefaultHostname) {
    coffin::ns::UtsNamespace ns;
    EXPECT_TRUE(ns.hostname().empty());
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_UtsNamespace_CustomHostname
 * @brief Verify that UtsNamespace stores the custom hostname.
 */
TEST(UtsNamespaceTest, unit_UtsNamespace_CustomHostname) {
    coffin::ns::UtsNamespace ns("test-container");
    EXPECT_EQ(ns.hostname(), "test-container");
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_UtsNamespace_SetupPrivileged
 * @brief Verify that UTS namespace setup succeeds or fails gracefully.
 */
TEST(UtsNamespaceTest, unit_UtsNamespace_SetupPrivileged) {
    coffin::ns::UtsNamespace ns("coffin-test");

    try {
        ns.setup();
        EXPECT_TRUE(ns.isSetUp());
    } catch (const coffin::CoffinException&) {
        EXPECT_FALSE(ns.isSetUp());
    }
}

#endif // __linux__

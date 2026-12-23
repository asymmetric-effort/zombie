/**
 * @file unit_NetworkNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/NetworkNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <gtest/gtest.h>

/**
 * @name unit_NetworkNamespace_InitialState
 * @brief Verify that NetworkNamespace starts as not set up.
 */
TEST(NetworkNamespaceTest, unit_NetworkNamespace_InitialState) {
    coffin::ns::NetworkNamespace ns;
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_NetworkNamespace_SetupPrivileged
 * @brief Verify that network namespace setup succeeds or fails gracefully.
 */
TEST(NetworkNamespaceTest, unit_NetworkNamespace_SetupPrivileged) {
    coffin::ns::NetworkNamespace ns;

    try {
        ns.setup();
        EXPECT_TRUE(ns.isSetUp());
    } catch (const coffin::CoffinException&) {
        EXPECT_FALSE(ns.isSetUp());
    }
}

#endif // __linux__

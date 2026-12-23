/**
 * @file unit_CgroupNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/CgroupNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <gtest/gtest.h>

/**
 * @name unit_CgroupNamespace_InitialState
 * @brief Verify that CgroupNamespace starts as not set up.
 */
TEST(CgroupNamespaceTest, unit_CgroupNamespace_InitialState) {
    coffin::ns::CgroupNamespace ns;
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_CgroupNamespace_SetupPrivileged
 * @brief Verify that cgroup namespace setup succeeds or fails gracefully.
 */
TEST(CgroupNamespaceTest, unit_CgroupNamespace_SetupPrivileged) {
    coffin::ns::CgroupNamespace ns;

    try {
        ns.setup();
        EXPECT_TRUE(ns.isSetUp());
    } catch (const coffin::CoffinException&) {
        EXPECT_FALSE(ns.isSetUp());
    }
}

#endif // __linux__

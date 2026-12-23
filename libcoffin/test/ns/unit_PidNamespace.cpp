/**
 * @file unit_PidNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/PidNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <gtest/gtest.h>

/**
 * @name unit_PidNamespace_InitialState
 * @brief Verify that PidNamespace starts as not set up.
 */
TEST(PidNamespaceTest, unit_PidNamespace_InitialState) {
    coffin::ns::PidNamespace ns;
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_PidNamespace_SetupPrivileged
 * @brief Verify that PID namespace setup succeeds or fails gracefully.
 *
 * In a Docker container without privileges, unshare(CLONE_NEWPID) will
 * fail with EPERM. This test verifies correct behavior in both cases.
 */
TEST(PidNamespaceTest, unit_PidNamespace_SetupPrivileged) {
    coffin::ns::PidNamespace ns;

    try {
        ns.setup();
        EXPECT_TRUE(ns.isSetUp());
    } catch (const coffin::CoffinException&) {
        // Expected in unprivileged environments.
        EXPECT_FALSE(ns.isSetUp());
    }
}

#endif // __linux__

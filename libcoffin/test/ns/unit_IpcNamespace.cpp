/**
 * @file unit_IpcNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/ns/IpcNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <gtest/gtest.h>

/**
 * @name unit_IpcNamespace_InitialState
 * @brief Verify that IpcNamespace starts as not set up.
 */
TEST(IpcNamespaceTest, unit_IpcNamespace_InitialState) {
    coffin::ns::IpcNamespace ns;
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_IpcNamespace_SetupPrivileged
 * @brief Verify that IPC namespace setup succeeds or fails gracefully.
 */
TEST(IpcNamespaceTest, unit_IpcNamespace_SetupPrivileged) {
    coffin::ns::IpcNamespace ns;

    try {
        ns.setup();
        EXPECT_TRUE(ns.isSetUp());
    } catch (const coffin::CoffinException&) {
        EXPECT_FALSE(ns.isSetUp());
    }
}

#endif // __linux__

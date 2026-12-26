/**
 * @file unit_NetworkNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/ns/NetworkNamespace.h"

#include <gtest/gtest.h>
#include <sched.h>
#include <unistd.h>

/**
 * @name unit_NetworkNamespace_InitialState
 * @brief Verify that NetworkNamespace starts as not set up.
 */
TEST(NetworkNamespaceTest, unit_NetworkNamespace_InitialState) {
    coffin::ns::NetworkNamespace const ns;
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_NetworkNamespace_Setup
 * @brief Verify that setup() succeeds if the kernel permits it, and throws if not.
 *
 * It runs in a child process, because it changes the namespaces of its process.
 */
TEST(NetworkNamespaceTest, unit_NetworkNamespace_Setup) {
    EXPECT_EXIT(
        {
            const bool permitted = ::unshare(CLONE_NEWNET) == 0;
            coffin::ns::NetworkNamespace ns;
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

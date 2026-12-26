/**
 * @file unit_IpcNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/ns/IpcNamespace.h"

#include <gtest/gtest.h>
#include <sched.h>
#include <unistd.h>

/**
 * @name unit_IpcNamespace_InitialState
 * @brief Verify that IpcNamespace starts as not set up.
 */
TEST(IpcNamespaceTest, unit_IpcNamespace_InitialState) {
    coffin::ns::IpcNamespace const ns;
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_IpcNamespace_Setup
 * @brief Verify that setup() succeeds if the kernel permits it, and throws if not.
 *
 * It runs in a child process, because it changes the namespaces of its process.
 */
TEST(IpcNamespaceTest, unit_IpcNamespace_Setup) {
    EXPECT_EXIT(
        {
            const bool permitted = ::unshare(CLONE_NEWIPC) == 0;
            coffin::ns::IpcNamespace ns;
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

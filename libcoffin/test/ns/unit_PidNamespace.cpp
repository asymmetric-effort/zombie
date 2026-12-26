/**
 * @file unit_PidNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <stdlib.h>
#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/ns/PidNamespace.h"

#include <gtest/gtest.h>
#include <sched.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>

/**
 * @name unit_PidNamespace_InitialState
 * @brief Verify that PidNamespace starts as not set up.
 */
TEST(PidNamespaceTest, unit_PidNamespace_InitialState) {
    coffin::ns::PidNamespace const ns;
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_PidNamespace_Setup
 * @brief Verify that setup() succeeds if the kernel permits it, and throws if not.
 *
 * It runs in a child process, because it changes the namespaces of its process.
 */
TEST(PidNamespaceTest, unit_PidNamespace_Setup) {
    EXPECT_EXIT(
        {
            // The kernel permits only one call in each process, so another
            // process finds out whether it is permitted.
            const pid_t probe = ::fork();
            if (probe == 0) {
                ::_exit(::unshare(CLONE_NEWPID) == 0 ? 0 : 1);
            }
            int status = 0;
            if (probe < 0 || ::waitpid(probe, &status, 0) != probe) {
                ::_exit(2);
            }
            const bool permitted = WIFEXITED(status) && WEXITSTATUS(status) == 0;
            coffin::ns::PidNamespace ns;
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

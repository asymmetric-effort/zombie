/**
 * @file unit_ChildProcess.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/common/exceptions/SystemException.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <cerrno>
#include <csignal>

/**
 * @name unit_ChildProcess_Results
 * @brief Verify the result for each way in which a child process can end.
 */
TEST(ChildProcessTest, unit_ChildProcess_Results) {
    using coffin::test::runInChild;
    EXPECT_EQ(runInChild([] { return 3; }), 3);
    EXPECT_EQ(runInChild([]() -> int { throw coffin::SystemException("a", EPERM); }), coffin::test::kNotPermitted);
    EXPECT_EQ(runInChild([]() -> int { throw coffin::SystemException("a", EINVAL); }), coffin::test::kFailed);
    EXPECT_EQ(runInChild([]() -> int { throw coffin::CoffinException("a"); }), coffin::test::kFailed);
    EXPECT_EQ(runInChild([] { return std::raise(SIGKILL); }), coffin::test::kNoExitCode);
}

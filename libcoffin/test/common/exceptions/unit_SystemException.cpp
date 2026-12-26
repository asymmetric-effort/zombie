/**
 * @file unit_SystemException.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/SystemException.h"

#include <gtest/gtest.h>

#include <cerrno>
#include <string>

/**
 * @name unit_SystemException_Message
 * @brief Verify that the message has the operation and the text of the error.
 */
TEST(SystemExceptionTest, unit_SystemException_Message) {
    const coffin::SystemException error("mount failed", EPERM);
    EXPECT_EQ(std::string(error.what()), "mount failed: Operation not permitted");
    EXPECT_EQ(error.errorNumber(), EPERM);
}

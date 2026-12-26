/**
 * @file unit_CoffinException.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/CoffinException.h"

#include <gtest/gtest.h>

#include <exception>
#include <stdexcept>
#include <string>

/**
 * @name unit_CoffinException
 * @brief Verify that CoffinException inherits std::runtime_error and carries the correct message.
 */
TEST(CoffinExceptionTest, unit_CoffinException) {
    const std::string message = "test error message";
    const coffin::CoffinException error(message);

    // Verify the message is preserved.
    EXPECT_STREQ(error.what(), message.c_str());

    // Verify it is catchable as std::runtime_error.
    try {
        throw coffin::CoffinException("catch test");
    } catch (const std::runtime_error& e) {
        EXPECT_STREQ(e.what(), "catch test");
    }

    // Verify it is catchable as std::exception.
    try {
        throw coffin::CoffinException("base catch test");
    } catch (const std::exception& e) {
        EXPECT_STREQ(e.what(), "base catch test");
    }
}

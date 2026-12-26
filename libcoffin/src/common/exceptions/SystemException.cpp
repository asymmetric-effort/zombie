/**
 * @file SystemException.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/SystemException.h"

#include "coffin/common/exceptions/CoffinException.h"

#include <string>
#include <system_error>

namespace coffin {

/**
 * @name SystemException
 * @brief Construct a message from the operation and the text of the error.
 * @param operation Description of what failed.
 * @param error_number The value of errno after the system call.
 */
SystemException::SystemException(const std::string& operation, int error_number)
    : CoffinException(operation + ": " + std::system_category().message(error_number)), error_number_(error_number) {}

/**
 * @name errorNumber
 * @brief Return the value of errno after the system call.
 * @return The error number.
 */
int SystemException::errorNumber() const noexcept { return error_number_; }

}  // namespace coffin

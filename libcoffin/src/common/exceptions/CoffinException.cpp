/**
 * @file CoffinException.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/CoffinException.h"

#include <stdexcept>
#include <string>

namespace coffin {

/**
 * @name CoffinException
 * @brief Construct a CoffinException with the given message.
 * @param message Description of the error.
 */
CoffinException::CoffinException(const std::string& message) : std::runtime_error(message) {}

}  // namespace coffin

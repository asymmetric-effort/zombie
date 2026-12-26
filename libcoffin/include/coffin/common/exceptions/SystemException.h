/**
 * @file SystemException.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifndef COFFIN_COMMON_EXCEPTIONS_SYSTEMEXCEPTION_H
#define COFFIN_COMMON_EXCEPTIONS_SYSTEMEXCEPTION_H

#include "coffin/common/exceptions/CoffinException.h"

#include <string>

namespace coffin {

/**
 * @name SystemException
 * @brief Exception for a system call that failed.
 */
class SystemException : public CoffinException {
public:
    /**
     * @name SystemException
     * @brief Construct a message from the operation and the text of the error.
     * @param operation Description of what failed.
     * @param error_number The value of errno after the system call.
     */
    SystemException(const std::string& operation, int error_number);

    /**
     * @name errorNumber
     * @brief Return the value of errno after the system call.
     * @return The error number.
     */
    [[nodiscard]] int errorNumber() const noexcept;

private:
    /// @name error_number_
    /// @brief The value of errno after the system call.
    int error_number_;
};

}  // namespace coffin

#endif  // COFFIN_COMMON_EXCEPTIONS_SYSTEMEXCEPTION_H

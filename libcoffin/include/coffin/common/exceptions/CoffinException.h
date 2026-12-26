/**
 * @file CoffinException.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifndef COFFIN_COMMON_EXCEPTIONS_COFFINEXCEPTION_H
#define COFFIN_COMMON_EXCEPTIONS_COFFINEXCEPTION_H

#include <stdexcept>
#include <string>

namespace coffin {

/**
 * @name CoffinException
 * @brief Base exception class for all libcoffin errors.
 *
 * Every custom exception in libcoffin derives from this class, which itself
 * inherits from std::runtime_error. Code never throws a standard library
 * exception directly.
 */
class CoffinException : public std::runtime_error {
public:
    /**
     * @name CoffinException
     * @brief Construct a CoffinException with the given message.
     * @param message Description of the error.
     */
    explicit CoffinException(const std::string& message);

    /**
     * @name ~CoffinException
     * @brief Default virtual destructor (Rule of Zero).
     */
    ~CoffinException() override = default;

    CoffinException(const CoffinException&) = default;
    CoffinException& operator=(const CoffinException&) = default;
    CoffinException(CoffinException&&) = default;
    CoffinException& operator=(CoffinException&&) = default;
};

}  // namespace coffin

#endif  // COFFIN_COMMON_EXCEPTIONS_COFFINEXCEPTION_H

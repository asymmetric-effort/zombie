/**
 * @file ChildProcess.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifndef COFFIN_TEST_CHILDPROCESS_H
#define COFFIN_TEST_CHILDPROCESS_H

#include <functional>

namespace coffin::test {

/// @brief Result of a body that the system does not permit (EPERM).
inline constexpr int kNotPermitted = 77;

/// @brief Result of a body that failed with another exception.
inline constexpr int kFailed = 78;

/// @brief Result if the child process did not exit normally.
inline constexpr int kNoExitCode = -1;

/**
 * @name runInChild
 * @brief Run a function in a child process.
 *
 * A test uses this for an operation that changes its process, such as its
 * namespaces or its system call filter.
 *
 * @param body The function to run. It returns the exit code of the child.
 * @return The exit code, or one of the constants above.
 */
int runInChild(const std::function<int()>& body);

}  // namespace coffin::test

#endif  // COFFIN_TEST_CHILDPROCESS_H

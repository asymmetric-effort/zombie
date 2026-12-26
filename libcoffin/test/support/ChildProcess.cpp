/**
 * @file ChildProcess.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/test/ChildProcess.h"

#include "coffin/common/exceptions/SystemException.h"

#include <cerrno>
#include <exception>
#include <functional>
#include <sys/wait.h>
#include <unistd.h>

namespace coffin::test {

/**
 * @name runInChild
 * @brief Run a function in a child process.
 * @param body The function to run. It returns the exit code of the child.
 * @return The exit code, or one of the constants of the header.
 */
int runInChild(const std::function<int()>& body) {
    const auto child = ::fork();
    if (child == 0) {
        int code = kFailed;
        try {
            code = body();
        } catch (const SystemException& error) {
            code = error.errorNumber() == EPERM ? kNotPermitted : kFailed;
        } catch (const std::exception&) {
            code = kFailed;
        }
        ::_exit(code);
    }
    int status = 0;
    if (child < 0 || ::waitpid(child, &status, 0) != child || !WIFEXITED(status)) {
        return kNoExitCode;
    }
    return WEXITSTATUS(status);
}

}  // namespace coffin::test

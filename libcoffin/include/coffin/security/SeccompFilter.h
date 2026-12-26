/**
 * @file SeccompFilter.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Seccomp BPF filter for container syscall restriction.
 */

#ifndef COFFIN_SECURITY_SECCOMPFILTER_H
#define COFFIN_SECURITY_SECCOMPFILTER_H

#ifdef __linux__

#include <cstdint>
#include <linux/filter.h>
#include <vector>

namespace coffin::security {

/**
 * @name SeccompFilter
 * @brief Builds and applies a seccomp BPF filter that allows only
 *        the system calls needed by a Go program.
 *
 * The filter is constructed as a classic BPF program that checks the
 * syscall number on the architecture of the build. Allowed syscalls return
 * SECCOMP_RET_ALLOW; all others return SECCOMP_RET_KILL_PROCESS.
 *
 * The filter must be applied after all other security measures
 * (capabilities, no_new_privs) are in place, as seccomp is
 * irreversible once applied.
 */
class SeccompFilter {
public:
    /**
     * @name SeccompFilter
     * @brief Construct a SeccompFilter with the default allowed syscall list.
     *
     * The default list includes all syscalls needed by a Go runtime.
     */
    SeccompFilter();

    /**
     * @name ~SeccompFilter
     * @brief Default destructor.
     */
    ~SeccompFilter() = default;

    SeccompFilter(const SeccompFilter&) = default;
    SeccompFilter& operator=(const SeccompFilter&) = default;
    SeccompFilter(SeccompFilter&&) = default;
    SeccompFilter& operator=(SeccompFilter&&) = default;

    /**
     * @name buildProgram
     * @brief Build the BPF filter program from the allowed syscall list.
     * @return Vector of BPF instructions forming the filter program.
     */
    [[nodiscard]] std::vector<struct sock_filter> buildProgram() const;

    /**
     * @name apply
     * @brief Apply the seccomp filter to the current process.
     *
     * This sets PR_SET_NO_NEW_PRIVS (if not already set) and installs
     * the BPF filter via prctl(PR_SET_SECCOMP, SECCOMP_MODE_FILTER).
     *
     * @throws coffin::CoffinException on failure (EPERM, EINVAL, etc.).
     */
    void apply() const;

    /**
     * @name allowedSyscalls
     * @brief Return the list of allowed syscall numbers.
     * @return Const reference to the vector of allowed syscall numbers.
     */
    [[nodiscard]] const std::vector<std::uint32_t>& allowedSyscalls() const noexcept;

    /**
     * @name instructionCount
     * @brief Return the number of BPF instructions in the built program.
     * @return Number of instructions.
     */
    [[nodiscard]] std::size_t instructionCount() const;

private:
    std::vector<std::uint32_t> allowed_syscalls_;  ///< Sorted list of allowed syscall numbers.
};

}  // namespace coffin::security

#endif  // __linux__
#endif  // COFFIN_SECURITY_SECCOMPFILTER_H

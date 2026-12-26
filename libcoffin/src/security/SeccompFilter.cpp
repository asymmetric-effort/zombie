/**
 * @file SeccompFilter.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Seccomp BPF filter implementation.
 */

#include <cstddef>
#include <cstdint>
#include <linux/bpf_common.h>
#include <linux/prctl.h>
#include <string>
#include <vector>
#ifdef __linux__

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/security/SeccompFilter.h"

#include <algorithm>
#include <cerrno>
#include <linux/audit.h>
#include <linux/filter.h>
#include <linux/seccomp.h>
#include <sys/prctl.h>
#include <sys/syscall.h>

#ifdef __x86_64__
#define COFFIN_AUDIT_ARCH AUDIT_ARCH_X86_64
#endif
#ifdef __aarch64__
#define COFFIN_AUDIT_ARCH AUDIT_ARCH_AARCH64
#endif
#ifndef COFFIN_AUDIT_ARCH
#error "libcoffin supports only arm64 and x86_64"
#endif

namespace coffin::security {

namespace {

/**
 * @name defaultSyscalls
 * @brief Return all system calls that a Go runtime needs.
 * @return The sorted numbers for the architecture that libcoffin is compiled for.
 */
std::vector<std::uint32_t> defaultSyscalls() {
    std::vector<std::uint32_t> syscalls = {
        SYS_read,
        SYS_write,
        SYS_close,
        SYS_fstat,
        SYS_mmap,
        SYS_mprotect,
        SYS_munmap,
        SYS_brk,
        SYS_rt_sigaction,
        SYS_rt_sigprocmask,
        SYS_rt_sigreturn,
        SYS_ioctl,
        SYS_pread64,
        SYS_pwrite64,
        SYS_readv,
        SYS_writev,
        SYS_sched_yield,
        SYS_mremap,
        SYS_msync,
        SYS_madvise,
        SYS_shmget,
        SYS_shmat,
        SYS_shmctl,
        SYS_dup,
        SYS_nanosleep,
        SYS_getitimer,
        SYS_setitimer,
        SYS_getpid,
        SYS_socket,
        SYS_connect,
        SYS_accept,
        SYS_sendto,
        SYS_recvfrom,
        SYS_sendmsg,
        SYS_recvmsg,
        SYS_shutdown,
        SYS_bind,
        SYS_listen,
        SYS_getsockname,
        SYS_getpeername,
        SYS_socketpair,
        SYS_setsockopt,
        SYS_getsockopt,
        SYS_clone,
        SYS_execve,
        SYS_exit,
        SYS_wait4,
        SYS_kill,
        SYS_uname,
        SYS_fcntl,
        SYS_flock,
        SYS_fsync,
        SYS_fdatasync,
        SYS_truncate,
        SYS_ftruncate,
        SYS_getcwd,
        SYS_chdir,
        SYS_fchmod,
        SYS_fchown,
        SYS_umask,
        SYS_gettimeofday,
        SYS_getrlimit,
        SYS_getrusage,
        SYS_sysinfo,
        SYS_times,
        SYS_getuid,
        SYS_getgid,
        SYS_geteuid,
        SYS_getegid,
        SYS_setpgid,
        SYS_getppid,
        SYS_setsid,
        SYS_getgroups,
        SYS_setgroups,
        SYS_sigaltstack,
        SYS_mlock,
        SYS_munlock,
        SYS_futex,
        SYS_epoll_ctl,
        SYS_openat,
        SYS_mkdirat,
        SYS_newfstatat,
        SYS_unlinkat,
        SYS_renameat,
        SYS_pipe2,
        SYS_epoll_create1,
        SYS_prlimit64,
        SYS_getrandom,
        SYS_memfd_create,
        SYS_clone3,
        SYS_close_range,
#ifdef SYS_epoll_pwait2
        SYS_epoll_pwait2,
#endif
        SYS_exit_group,
        SYS_set_tid_address,
        SYS_set_robust_list,
        SYS_tgkill,
        SYS_clock_gettime,
        SYS_clock_nanosleep,
        // Calls that replace the x86_64-only calls below. arm64 has only these.
        SYS_faccessat,
        SYS_pselect6,
        SYS_ppoll,
        SYS_dup3,
        SYS_getdents64,
        SYS_linkat,
        SYS_symlinkat,
        SYS_readlinkat,
        SYS_fchmodat,
        SYS_fchownat,
        SYS_getpgid,
        SYS_epoll_pwait,
#ifdef __x86_64__
        // Older calls that exist on x86_64 and not on arm64.
        SYS_access,
        SYS_pipe,
        SYS_select,
        SYS_dup2,
        SYS_pause,
        SYS_alarm,
        SYS_fork,
        SYS_getdents,
        SYS_rename,
        SYS_mkdir,
        SYS_rmdir,
        SYS_link,
        SYS_unlink,
        SYS_symlink,
        SYS_readlink,
        SYS_chmod,
        SYS_chown,
        SYS_lchown,
        SYS_getpgrp,
        SYS_epoll_create,
        SYS_epoll_wait,
        SYS_arch_prctl,
#endif
    };

    // Sort for deterministic BPF program generation.
    std::ranges::sort(syscalls);

    // Remove duplicates (should not exist, but be safe).
    const auto duplicates = std::ranges::unique(syscalls);
    syscalls.erase(duplicates.begin(), duplicates.end());
    return syscalls;
}

}  // namespace

/**
 * @name SeccompFilter
 * @brief Construct a SeccompFilter with the default allowed syscall list.
 *
 * The default list includes all syscalls needed by a Go runtime on the
 * architecture that libcoffin is compiled for.
 */
SeccompFilter::SeccompFilter() : allowed_syscalls_(defaultSyscalls()) {}

/**
 * @name buildProgram
 * @brief Build the BPF filter program from the allowed syscall list.
 *
 * The program structure:
 * 1. Load the architecture from seccomp_data.
 * 2. If it is not the architecture of this build, kill the process.
 * 3. Load the syscall number from seccomp_data.
 * 4. For each allowed syscall, jump to ALLOW if matched.
 * 5. Default: KILL_PROCESS.
 * 6. ALLOW: return SECCOMP_RET_ALLOW.
 *
 * @return Vector of BPF instructions forming the filter program.
 */
std::vector<struct sock_filter> SeccompFilter::buildProgram() const {
    std::vector<struct sock_filter> prog;

    // Load architecture (seccomp_data offset 4).
    prog.push_back(BPF_STMT(BPF_LD | BPF_W | BPF_ABS, 4));

    // Check that the architecture is the one of this build.
    prog.push_back(BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, COFFIN_AUDIT_ARCH, 1, 0));

    // Another architecture: kill process.
    prog.push_back(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_KILL_PROCESS));

    // Load syscall number (seccomp_data offset 0).
    prog.push_back(BPF_STMT(BPF_LD | BPF_W | BPF_ABS, 0));

    // For each allowed syscall: if match, jump to ALLOW (at end).
    // The ALLOW instruction is at: current_pos + (remaining_syscalls) + 1 (the KILL)
    // For syscall i (0-indexed from here), jump forward by (count - i - 1 + 1) = (count - i) on match.
    auto const count = allowed_syscalls_.size();
    for (std::size_t i = 0; i < count; ++i) {
        // If matches, jump to ALLOW. jt = distance to ALLOW, jf = 0 (next instruction).
        auto jump_to_allow = static_cast<std::uint8_t>(count - i);
        prog.push_back(BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, allowed_syscalls_[i], jump_to_allow, 0));
    }

    // Default: kill process.
    prog.push_back(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_KILL_PROCESS));

    // ALLOW: return allow.
    prog.push_back(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_ALLOW));

    return prog;
}

/**
 * @name apply
 * @brief Apply the seccomp filter to the current process.
 *
 * Sets PR_SET_NO_NEW_PRIVS (required before seccomp filter) and installs
 * the BPF filter via prctl(PR_SET_SECCOMP, SECCOMP_MODE_FILTER).
 *
 * @throws coffin::CoffinException on failure.
 */
void SeccompFilter::apply() const {
    // PR_SET_NO_NEW_PRIVS is required before applying a seccomp filter
    // as an unprivileged process.
    if (::prctl(PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != 0) {
        throw SystemException("prctl(PR_SET_NO_NEW_PRIVS) failed", errno);
    }

    auto prog = buildProgram();

    struct sock_fprog fprog{};
    fprog.len = static_cast<decltype(fprog.len)>(prog.size());
    fprog.filter = prog.data();

    if (::prctl(PR_SET_SECCOMP, SECCOMP_MODE_FILTER, &fprog) != 0) {
        throw SystemException("prctl(PR_SET_SECCOMP) failed", errno);
    }
}

/**
 * @name allowedSyscalls
 * @brief Return the list of allowed syscall numbers.
 * @return Const reference to the vector of allowed syscall numbers.
 */
const std::vector<std::uint32_t>& SeccompFilter::allowedSyscalls() const noexcept { return allowed_syscalls_; }

/**
 * @name instructionCount
 * @brief Return the number of BPF instructions in the built program.
 * @return Number of instructions.
 */
std::size_t SeccompFilter::instructionCount() const { return buildProgram().size(); }

}  // namespace coffin::security

#endif  // __linux__

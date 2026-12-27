/**
 * @file FdPasser.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief File descriptor passing implementation using sendmsg/recvmsg with SCM_RIGHTS.
 */

#include <asm-generic/socket.h>
#include <bits/types/struct_iovec.h>
#include <string>
#include <vector>
#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/common/exceptions/SystemException.h"
#include "coffin/fd/FdPasser.h"

#include <cerrno>
#include <cstring>
#include <sys/socket.h>
#include <unistd.h>

namespace coffin::fd {

namespace {

/// @brief The limit of the kernel for one message (SCM_MAX_FD).
constexpr std::size_t kMaxFds = 253;

}  // namespace

/**
 * @name SocketPair
 * @brief Create a connected AF_UNIX SOCK_STREAM socket pair.
 * @throws coffin::CoffinException if socketpair(2) fails.
 */
SocketPair::SocketPair() {
    if (::socketpair(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0, fds_.data()) != 0) {
        throw SystemException("socketpair failed", errno);
    }
}

/**
 * @name ~SocketPair
 * @brief Close both sockets if still open.
 */
SocketPair::~SocketPair() {
    if (fds_[0] >= 0) {
        ::close(fds_[0]);
    }
    if (fds_[1] >= 0) {
        ::close(fds_[1]);
    }
}

/**
 * @name SocketPair
 * @brief Move constructor. Transfers ownership of both file descriptors.
 * @param other Source SocketPair to move from.
 */
SocketPair::SocketPair(SocketPair&& other) noexcept : fds_{other.fds_[0], other.fds_[1]} {
    other.fds_[0] = -1;
    other.fds_[1] = -1;
}

/**
 * @name operator=
 * @brief Move assignment. Transfers ownership of both file descriptors.
 * @param other Source SocketPair to move from.
 * @return Reference to this SocketPair.
 */
SocketPair& SocketPair::operator=(SocketPair&& other) noexcept {
    if (this != &other) {
        if (fds_[0] >= 0) {
            ::close(fds_[0]);
        }
        if (fds_[1] >= 0) {
            ::close(fds_[1]);
        }
        fds_[0] = other.fds_[0];
        fds_[1] = other.fds_[1];
        other.fds_[0] = -1;
        other.fds_[1] = -1;
    }
    return *this;
}

/**
 * @name parentFd
 * @brief Return the parent-side file descriptor (index 0).
 * @return File descriptor for the parent side.
 */
int SocketPair::parentFd() const noexcept { return fds_[0]; }

/**
 * @name childFd
 * @brief Return the child-side file descriptor (index 1).
 * @return File descriptor for the child side.
 */
int SocketPair::childFd() const noexcept { return fds_[1]; }

/**
 * @name closeParent
 * @brief Close the parent-side file descriptor.
 */
void SocketPair::closeParent() {
    if (fds_[0] >= 0) {
        ::close(fds_[0]);
        fds_[0] = -1;
    }
}

/**
 * @name closeChild
 * @brief Close the child-side file descriptor.
 */
void SocketPair::closeChild() {
    if (fds_[1] >= 0) {
        ::close(fds_[1]);
        fds_[1] = -1;
    }
}

/**
 * @name sendFds
 * @brief Send one or more file descriptors over a Unix domain socket.
 * @param socket_fd The Unix domain socket to send over.
 * @param fds Vector of file descriptors to send.
 * @throws coffin::CoffinException if sendmsg(2) fails.
 */
void FdPasser::sendFds(int socket_fd, const std::vector<int>& fds) {
    if (fds.empty()) {
        throw CoffinException("sendFds: no file descriptors to send");
    }
    if (fds.size() > maxFds()) {
        throw CoffinException("sendFds: too many file descriptors");
    }

    // Set up the iovec with a single dummy byte (required by sendmsg).
    char dummy = '\0';
    struct iovec iov{};
    iov.iov_base = &dummy;
    iov.iov_len = 1;

    // Allocate control message buffer for the file descriptors.
    auto payload_size = fds.size() * sizeof(int);
    auto cmsg_space = CMSG_SPACE(payload_size);
    std::vector<char> cmsg_buf(cmsg_space, 0);

    struct msghdr msg{};
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    msg.msg_control = cmsg_buf.data();
    msg.msg_controllen = static_cast<socklen_t>(cmsg_space);

    struct cmsghdr* cmsg = CMSG_FIRSTHDR(&msg);
    cmsg->cmsg_level = SOL_SOCKET;
    cmsg->cmsg_type = SCM_RIGHTS;
    cmsg->cmsg_len = CMSG_LEN(payload_size);
    std::memcpy(CMSG_DATA(cmsg), fds.data(), payload_size);

    auto const sent = ::sendmsg(socket_fd, &msg, 0);
    if (sent < 0) {
        throw SystemException("sendmsg failed", errno);
    }
}

/**
 * @name recvFds
 * @brief Receive one or more file descriptors from a Unix domain socket.
 * @param receiver The socket and the number of descriptors to receive.
 * @return Vector of received file descriptors.
 * @throws coffin::CoffinException if recvmsg(2) fails or count mismatch.
 */
std::vector<int> FdPasser::recvFds(FdReceiver receiver) {
    const std::size_t expected_count = receiver.expected_count;
    if (expected_count == 0) {
        throw CoffinException("recvFds: expected_count must be positive");
    }
    if (expected_count > maxFds()) {
        throw CoffinException("recvFds: expected_count exceeds maximum");
    }

    // Set up the iovec for the dummy byte.
    char dummy = '\0';
    struct iovec iov{};
    iov.iov_base = &dummy;
    iov.iov_len = 1;

    // Allocate control message buffer.
    auto payload_size = expected_count * sizeof(int);
    auto cmsg_space = CMSG_SPACE(payload_size);
    std::vector<char> cmsg_buf(cmsg_space, 0);

    struct msghdr msg{};
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    msg.msg_control = cmsg_buf.data();
    msg.msg_controllen = static_cast<socklen_t>(cmsg_space);

    auto const received = ::recvmsg(receiver.socket_fd, &msg, MSG_CMSG_CLOEXEC);
    if (received < 0) {
        throw SystemException("recvmsg failed", errno);
    }

    // Extract file descriptors from the control message.
    struct cmsghdr* cmsg = CMSG_FIRSTHDR(&msg);
    if (cmsg == nullptr || cmsg->cmsg_level != SOL_SOCKET || cmsg->cmsg_type != SCM_RIGHTS) {
        throw CoffinException("recvFds: no SCM_RIGHTS message received");
    }

    auto received_size = cmsg->cmsg_len - CMSG_LEN(0);
    std::size_t const received_count = received_size / sizeof(int);
    std::vector<int> result(received_count);
    std::memcpy(result.data(), CMSG_DATA(cmsg), received_count * sizeof(int));
    if (received_count != expected_count) {
        // Close any received fds to avoid leaks.
        for (const int received_fd : result) {
            ::close(received_fd);
        }
        throw CoffinException("recvFds: expected " + std::to_string(expected_count) + " fds, received " +
                              std::to_string(received_count));
    }

    return result;
}

/**
 * @name maxFds
 * @brief Return the maximum number of file descriptors that can be passed at once.
 * @return Maximum number of file descriptors per message.
 */
std::size_t FdPasser::maxFds() noexcept { return kMaxFds; }

}  // namespace coffin::fd

#endif  // __linux__

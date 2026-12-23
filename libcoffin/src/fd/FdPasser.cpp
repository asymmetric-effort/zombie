/**
 * @file FdPasser.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief File descriptor passing implementation using sendmsg/recvmsg with SCM_RIGHTS.
 */

#ifdef __linux__

#include "coffin/fd/FdPasser.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <cerrno>
#include <cstring>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>

namespace coffin::fd {

/**
 * @name SocketPair
 * @brief Create a connected AF_UNIX SOCK_STREAM socket pair.
 * @throws coffin::CoffinException if socketpair(2) fails.
 */
SocketPair::SocketPair() {
    if (::socketpair(AF_UNIX, SOCK_STREAM, 0, fds_) != 0) {
        throw CoffinException("socketpair failed: " + std::string(std::strerror(errno)));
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
SocketPair::SocketPair(SocketPair&& other) noexcept
    : fds_{other.fds_[0], other.fds_[1]} {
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
int SocketPair::parentFd() const noexcept {
    return fds_[0];
}

/**
 * @name childFd
 * @brief Return the child-side file descriptor (index 1).
 * @return File descriptor for the child side.
 */
int SocketPair::childFd() const noexcept {
    return fds_[1];
}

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
    if (static_cast<int>(fds.size()) > maxFds()) {
        throw CoffinException("sendFds: too many file descriptors");
    }

    // Set up the iovec with a single dummy byte (required by sendmsg).
    char dummy = '\0';
    struct iovec iov {};
    iov.iov_base = &dummy;
    iov.iov_len = 1;

    // Allocate control message buffer for the file descriptors.
    auto payload_size = fds.size() * sizeof(int);
    auto cmsg_space = CMSG_SPACE(payload_size);
    std::vector<char> cmsg_buf(cmsg_space, 0);

    struct msghdr msg {};
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    msg.msg_control = cmsg_buf.data();
    msg.msg_controllen = static_cast<socklen_t>(cmsg_space);

    struct cmsghdr* cmsg = CMSG_FIRSTHDR(&msg);
    cmsg->cmsg_level = SOL_SOCKET;
    cmsg->cmsg_type = SCM_RIGHTS;
    cmsg->cmsg_len = CMSG_LEN(payload_size);
    std::memcpy(CMSG_DATA(cmsg), fds.data(), payload_size);

    ssize_t sent = ::sendmsg(socket_fd, &msg, 0);
    if (sent < 0) {
        throw CoffinException("sendmsg failed: " + std::string(std::strerror(errno)));
    }
}

/**
 * @name recvFds
 * @brief Receive one or more file descriptors from a Unix domain socket.
 * @param socket_fd The Unix domain socket to receive from.
 * @param expected_count Expected number of file descriptors.
 * @return Vector of received file descriptors.
 * @throws coffin::CoffinException if recvmsg(2) fails or count mismatch.
 */
std::vector<int> FdPasser::recvFds(int socket_fd, int expected_count) {
    if (expected_count <= 0) {
        throw CoffinException("recvFds: expected_count must be positive");
    }
    if (expected_count > maxFds()) {
        throw CoffinException("recvFds: expected_count exceeds maximum");
    }

    // Set up the iovec for the dummy byte.
    char dummy = '\0';
    struct iovec iov {};
    iov.iov_base = &dummy;
    iov.iov_len = 1;

    // Allocate control message buffer.
    auto payload_size = static_cast<size_t>(expected_count) * sizeof(int);
    auto cmsg_space = CMSG_SPACE(payload_size);
    std::vector<char> cmsg_buf(cmsg_space, 0);

    struct msghdr msg {};
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    msg.msg_control = cmsg_buf.data();
    msg.msg_controllen = static_cast<socklen_t>(cmsg_space);

    ssize_t received = ::recvmsg(socket_fd, &msg, 0);
    if (received < 0) {
        throw CoffinException("recvmsg failed: " + std::string(std::strerror(errno)));
    }

    // Extract file descriptors from the control message.
    struct cmsghdr* cmsg = CMSG_FIRSTHDR(&msg);
    if (cmsg == nullptr || cmsg->cmsg_level != SOL_SOCKET || cmsg->cmsg_type != SCM_RIGHTS) {
        throw CoffinException("recvFds: no SCM_RIGHTS message received");
    }

    auto received_size = cmsg->cmsg_len - CMSG_LEN(0);
    auto received_count = static_cast<int>(received_size / sizeof(int));
    if (received_count != expected_count) {
        // Close any received fds to avoid leaks.
        auto* fd_ptr = reinterpret_cast<int*>(CMSG_DATA(cmsg));
        for (int i = 0; i < received_count; ++i) {
            ::close(fd_ptr[i]);
        }
        throw CoffinException("recvFds: expected " + std::to_string(expected_count)
                            + " fds, received " + std::to_string(received_count));
    }

    std::vector<int> result(static_cast<size_t>(expected_count));
    std::memcpy(result.data(), CMSG_DATA(cmsg), payload_size);
    return result;
}

/**
 * @name maxFds
 * @brief Return the maximum number of file descriptors that can be passed at once.
 * @return Maximum number of file descriptors per message.
 */
int FdPasser::maxFds() noexcept {
    // Practical limit based on SCM_MAX_FD (253 on Linux).
    return 253;
}

} // namespace coffin::fd

#endif // __linux__

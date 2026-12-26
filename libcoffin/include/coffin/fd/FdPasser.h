/**
 * @file FdPasser.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief File descriptor passing over Unix domain sockets using SCM_RIGHTS.
 */

#ifndef COFFIN_FD_FDPASSER_H
#define COFFIN_FD_FDPASSER_H

#ifdef __linux__

#include <array>
#include <cstddef>
#include <vector>

namespace coffin::fd {

/**
 * @name SocketPair
 * @brief RAII wrapper around a Unix domain socket pair created with socketpair(2).
 *
 * Automatically closes both file descriptors on destruction. Move-only.
 */
class SocketPair {
public:
    /**
     * @name SocketPair
     * @brief Create a connected AF_UNIX SOCK_STREAM socket pair.
     * @throws coffin::CoffinException if socketpair(2) fails.
     */
    SocketPair();

    /**
     * @name ~SocketPair
     * @brief Close both sockets if still open.
     */
    ~SocketPair();

    SocketPair(const SocketPair&) = delete;
    SocketPair& operator=(const SocketPair&) = delete;

    /**
     * @name SocketPair
     * @brief Move constructor. Transfers ownership of both file descriptors.
     * @param other Source SocketPair to move from.
     */
    SocketPair(SocketPair&& other) noexcept;

    /**
     * @name operator=
     * @brief Move assignment. Transfers ownership of both file descriptors.
     * @param other Source SocketPair to move from.
     * @return Reference to this SocketPair.
     */
    SocketPair& operator=(SocketPair&& other) noexcept;

    /**
     * @name parentFd
     * @brief Return the parent-side file descriptor (index 0).
     * @return File descriptor for the parent side.
     */
    [[nodiscard]] int parentFd() const noexcept;

    /**
     * @name childFd
     * @brief Return the child-side file descriptor (index 1).
     * @return File descriptor for the child side.
     */
    [[nodiscard]] int childFd() const noexcept;

    /**
     * @name closeParent
     * @brief Close the parent-side file descriptor.
     */
    void closeParent();

    /**
     * @name closeChild
     * @brief Close the child-side file descriptor.
     */
    void closeChild();

private:
    std::array<int, 2> fds_{-1, -1};  ///< Socket pair file descriptors.
};

/**
 * @name FdReceiver
 * @brief What FdPasser::recvFds() receives, and from where.
 */
struct FdReceiver {
    int socket_fd = -1;              ///< The Unix socket to read.
    std::size_t expected_count = 0;  ///< The number of file descriptors to receive.
};

/**
 * @name FdPasser
 * @brief Sends and receives file descriptors over a Unix domain socket
 *        using sendmsg/recvmsg with SCM_RIGHTS ancillary data.
 *
 * This enables passing open file descriptors (sockets, pipes, stdin)
 * to a container process across namespace boundaries.
 */
class FdPasser {
public:
    /**
     * @name FdPasser
     * @brief Default constructor.
     */
    FdPasser() = default;

    /**
     * @name ~FdPasser
     * @brief Default destructor.
     */
    ~FdPasser() = default;

    FdPasser(const FdPasser&) = delete;
    FdPasser& operator=(const FdPasser&) = delete;
    FdPasser(FdPasser&&) = default;
    FdPasser& operator=(FdPasser&&) = default;

    /**
     * @name sendFds
     * @brief Send one or more file descriptors over a Unix domain socket.
     * @param socket_fd The Unix domain socket to send over.
     * @param fds Vector of file descriptors to send.
     * @throws coffin::CoffinException if sendmsg(2) fails.
     */
    static void sendFds(int socket_fd, const std::vector<int>& fds);

    /**
     * @name recvFds
     * @brief Receive one or more file descriptors from a Unix domain socket.
     * @param receiver The socket and the number of descriptors to receive.
     * @return Vector of received file descriptors.
     * @throws coffin::CoffinException if recvmsg(2) fails or count mismatch.
     */
    [[nodiscard]] static std::vector<int> recvFds(FdReceiver receiver);

    /**
     * @name maxFds
     * @brief Return the maximum number of file descriptors that can be passed at once.
     * @return Maximum number of file descriptors per message.
     */
    [[nodiscard]] static std::size_t maxFds() noexcept;
};

}  // namespace coffin::fd

#endif  // __linux__
#endif  // COFFIN_FD_FDPASSER_H

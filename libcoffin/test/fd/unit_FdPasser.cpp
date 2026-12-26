/**
 * @file unit_FdPasser.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <utility>
#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/fd/FdPasser.h"

#include <gtest/gtest.h>

#include <array>
#include <cstddef>
#include <fcntl.h>
#include <memory>
#include <string>
#include <unistd.h>

namespace {

/// @brief Size in bytes of the buffer for a read, more than each test sends.
constexpr std::size_t kReadSize = 64;

}  // namespace

/**
 * @name unit_FdPasser_SocketPairCreation
 * @brief Verify that SocketPair creates two valid file descriptors.
 */
TEST(FdPasserTest, unit_FdPasser_SocketPairCreation) {
    coffin::fd::SocketPair const pair;

    EXPECT_GE(pair.parentFd(), 0);
    EXPECT_GE(pair.childFd(), 0);
    EXPECT_NE(pair.parentFd(), pair.childFd());
}

/**
 * @name unit_FdPasser_SocketPairMove
 * @brief Verify that SocketPair can be move-constructed.
 */
TEST(FdPasserTest, unit_FdPasser_SocketPairMove) {
    auto source = std::make_unique<coffin::fd::SocketPair>();
    int const parent = source->parentFd();
    int const child = source->childFd();

    coffin::fd::SocketPair const target(std::move(*source));

    // The source owns nothing after the move, so it must not close the sockets.
    source.reset();
    EXPECT_EQ(target.parentFd(), parent);
    EXPECT_EQ(target.childFd(), child);
    EXPECT_NE(::fcntl(parent, F_GETFD), -1);
    EXPECT_NE(::fcntl(child, F_GETFD), -1);
}

/**
 * @name unit_FdPasser_SocketPairMoveAssign
 * @brief Verify that SocketPair supports move assignment.
 */
TEST(FdPasserTest, unit_FdPasser_SocketPairMoveAssign) {
    auto source = std::make_unique<coffin::fd::SocketPair>();
    coffin::fd::SocketPair target;
    int const parent = source->parentFd();
    int const child = source->childFd();
    int const replaced = target.parentFd();

    target = std::move(*source);

    // The source owns nothing after the move, so it must not close the sockets.
    source.reset();
    EXPECT_EQ(target.parentFd(), parent);
    EXPECT_EQ(target.childFd(), child);
    EXPECT_NE(::fcntl(parent, F_GETFD), -1);
    EXPECT_NE(::fcntl(child, F_GETFD), -1);
    EXPECT_EQ(::fcntl(replaced, F_GETFD), -1);
}

/**
 * @name unit_FdPasser_SocketPairClose
 * @brief Verify that individual sides of a SocketPair can be closed.
 */
TEST(FdPasserTest, unit_FdPasser_SocketPairClose) {
    coffin::fd::SocketPair pair;

    pair.closeParent();
    EXPECT_EQ(pair.parentFd(), -1);
    EXPECT_GE(pair.childFd(), 0);

    pair.closeChild();
    EXPECT_EQ(pair.childFd(), -1);
}

/**
 * @name unit_FdPasser_SendRecvSingleFd
 * @brief Verify sending and receiving a single file descriptor.
 */
TEST(FdPasserTest, unit_FdPasser_SendRecvSingleFd) {
    coffin::fd::SocketPair const transport;

    // Create a pipe to pass as an FD.
    std::array<int, 2> pipe_fds{};
    ASSERT_EQ(::pipe2(pipe_fds.data(), O_CLOEXEC), 0);

    // Send the write end of the pipe.
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe_fds[1]});

    // Receive the write end on the other side.
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);
    EXPECT_GE(received[0], 0);

    // The received FD should be a different number but refer to the same pipe.
    // Write through the received FD, read from the original read end.
    const std::string msg = "hello";
    EXPECT_EQ(::write(received[0], msg.data(), msg.size()), msg.size());

    std::array<char, kReadSize> buf{};
    EXPECT_EQ(::read(pipe_fds[0], buf.data(), buf.size()), msg.size());
    EXPECT_EQ(std::string(buf.data()), msg);

    ::close(pipe_fds[0]);
    ::close(pipe_fds[1]);
    ::close(received[0]);
}

/**
 * @name unit_FdPasser_SendRecvMultipleFds
 * @brief Verify sending and receiving multiple file descriptors.
 */
TEST(FdPasserTest, unit_FdPasser_SendRecvMultipleFds) {
    coffin::fd::SocketPair const transport;

    // Create two pipes.
    std::array<int, 2> pipe1{};
    std::array<int, 2> pipe2{};
    ASSERT_EQ(::pipe2(pipe1.data(), O_CLOEXEC), 0);
    ASSERT_EQ(::pipe2(pipe2.data(), O_CLOEXEC), 0);

    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe1[1], pipe2[1]});
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 2});

    ASSERT_EQ(received.size(), 2U);
    EXPECT_GE(received[0], 0);
    EXPECT_GE(received[1], 0);

    // Verify each received FD is functional.
    EXPECT_EQ(::write(received[0], "a", 1), 1);
    EXPECT_EQ(::write(received[1], "b", 1), 1);

    std::array<char, 2> buf1{};
    std::array<char, 2> buf2{};
    EXPECT_EQ(::read(pipe1[0], buf1.data(), 1), 1);
    EXPECT_EQ(::read(pipe2[0], buf2.data(), 1), 1);
    EXPECT_EQ(buf1[0], 'a');
    EXPECT_EQ(buf2[0], 'b');

    ::close(pipe1[0]);
    ::close(pipe1[1]);
    ::close(pipe2[0]);
    ::close(pipe2[1]);
    ::close(received[0]);
    ::close(received[1]);
}

/**
 * @name unit_FdPasser_SendEmptyThrows
 * @brief Verify that sending zero file descriptors throws.
 */
TEST(FdPasserTest, unit_FdPasser_SendEmptyThrows) {
    coffin::fd::SocketPair const pair;

    EXPECT_THROW(coffin::fd::FdPasser::sendFds(pair.parentFd(), {}), coffin::CoffinException);
}

/**
 * @name unit_FdPasser_RecvZeroThrows
 * @brief Verify that receiving zero file descriptors throws.
 */
TEST(FdPasserTest, unit_FdPasser_RecvZeroThrows) {
    coffin::fd::SocketPair const pair;

    EXPECT_THROW((void)coffin::fd::FdPasser::recvFds({.socket_fd = pair.childFd(), .expected_count = 0}),
                 coffin::CoffinException);
}

/**
 * @name unit_FdPasser_MaxFds
 * @brief Verify that maxFds returns a reasonable positive value.
 */
TEST(FdPasserTest, unit_FdPasser_MaxFds) {
    EXPECT_GT(coffin::fd::FdPasser::maxFds(), 0);
    EXPECT_LE(coffin::fd::FdPasser::maxFds(), 253);
}

/**
 * @name unit_FdPasser_SocketPairCommunication
 * @brief Verify that the socket pair supports bidirectional communication.
 */
TEST(FdPasserTest, unit_FdPasser_SocketPairCommunication) {
    coffin::fd::SocketPair const pair;

    // Write from parent side.
    const std::string msg = "test";
    EXPECT_EQ(::write(pair.parentFd(), msg.data(), msg.size()), msg.size());

    // Read from child side.
    std::array<char, kReadSize> buf{};
    EXPECT_EQ(::read(pair.childFd(), buf.data(), buf.size()), msg.size());
    EXPECT_EQ(std::string(buf.data()), msg);
}

/**
 * @name unit_FdPasser_DescriptorsCloseOnExec
 * @brief Verify that no program that the process starts inherits a descriptor.
 */
TEST(FdPasserTest, unit_FdPasser_DescriptorsCloseOnExec) {
    const coffin::fd::SocketPair transport;
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {STDERR_FILENO});
    const auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1);

    for (const int descriptor : {transport.parentFd(), transport.childFd(), received.front()}) {
        EXPECT_EQ(::fcntl(descriptor, F_GETFD), FD_CLOEXEC);
    }
    ::close(received.front());
}

#endif  // __linux__

/**
 * @file unit_FdPasser.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <utility>
#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/fd/FdPasser.h"

#include <cstring>
#include <fcntl.h>
#include <gtest/gtest.h>
#include <unistd.h>

/**
 * @name unit_FdPasser_SocketPairCreation
 * @brief Verify that SocketPair creates two valid file descriptors.
 */
TEST(FdPasserTest, unit_FdPasser_SocketPairCreation) {
    coffin::fd::SocketPair const sp;

    EXPECT_GE(sp.parentFd(), 0);
    EXPECT_GE(sp.childFd(), 0);
    EXPECT_NE(sp.parentFd(), sp.childFd());
}

/**
 * @name unit_FdPasser_SocketPairMove
 * @brief Verify that SocketPair can be move-constructed.
 */
TEST(FdPasserTest, unit_FdPasser_SocketPairMove) {
    coffin::fd::SocketPair sp1;
    int const parent = sp1.parentFd();
    int const child = sp1.childFd();

    coffin::fd::SocketPair const sp2(std::move(sp1));

    EXPECT_EQ(sp2.parentFd(), parent);
    EXPECT_EQ(sp2.childFd(), child);
    EXPECT_EQ(sp1.parentFd(), -1);
    EXPECT_EQ(sp1.childFd(), -1);
}

/**
 * @name unit_FdPasser_SocketPairMoveAssign
 * @brief Verify that SocketPair supports move assignment.
 */
TEST(FdPasserTest, unit_FdPasser_SocketPairMoveAssign) {
    coffin::fd::SocketPair sp1;
    coffin::fd::SocketPair sp2;
    int const parent = sp1.parentFd();

    sp2 = std::move(sp1);

    EXPECT_EQ(sp2.parentFd(), parent);
    EXPECT_EQ(sp1.parentFd(), -1);
}

/**
 * @name unit_FdPasser_SocketPairClose
 * @brief Verify that individual sides of a SocketPair can be closed.
 */
TEST(FdPasserTest, unit_FdPasser_SocketPairClose) {
    coffin::fd::SocketPair sp;

    sp.closeParent();
    EXPECT_EQ(sp.parentFd(), -1);
    EXPECT_GE(sp.childFd(), 0);

    sp.closeChild();
    EXPECT_EQ(sp.childFd(), -1);
}

/**
 * @name unit_FdPasser_SendRecvSingleFd
 * @brief Verify sending and receiving a single file descriptor.
 */
TEST(FdPasserTest, unit_FdPasser_SendRecvSingleFd) {
    coffin::fd::SocketPair const transport;

    // Create a pipe to pass as an FD.
    int pipe_fds[2];
    ASSERT_EQ(::pipe(pipe_fds), 0);

    // Send the write end of the pipe.
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe_fds[1]});

    // Receive the write end on the other side.
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);
    EXPECT_GE(received[0], 0);

    // The received FD should be a different number but refer to the same pipe.
    // Write through the received FD, read from the original read end.
    const char* msg = "hello";
    EXPECT_EQ(::write(received[0], msg, 5), 5);

    char buf[16] = {};
    EXPECT_EQ(::read(pipe_fds[0], buf, sizeof(buf)), 5);
    EXPECT_EQ(std::string(buf, 5), "hello");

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
    int pipe1[2];
    int pipe2[2];
    ASSERT_EQ(::pipe(pipe1), 0);
    ASSERT_EQ(::pipe(pipe2), 0);

    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe1[1], pipe2[1]});
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 2});

    ASSERT_EQ(received.size(), 2U);
    EXPECT_GE(received[0], 0);
    EXPECT_GE(received[1], 0);

    // Verify each received FD is functional.
    EXPECT_EQ(::write(received[0], "a", 1), 1);
    EXPECT_EQ(::write(received[1], "b", 1), 1);

    char buf1[2] = {};
    char buf2[2] = {};
    EXPECT_EQ(::read(pipe1[0], buf1, 1), 1);
    EXPECT_EQ(::read(pipe2[0], buf2, 1), 1);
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
    coffin::fd::SocketPair const sp;

    EXPECT_THROW(coffin::fd::FdPasser::sendFds(sp.parentFd(), {}), coffin::CoffinException);
}

/**
 * @name unit_FdPasser_RecvZeroThrows
 * @brief Verify that receiving zero file descriptors throws.
 */
TEST(FdPasserTest, unit_FdPasser_RecvZeroThrows) {
    coffin::fd::SocketPair const sp;

    EXPECT_THROW((void)coffin::fd::FdPasser::recvFds({.socket_fd = sp.childFd(), .expected_count = 0}),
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
    coffin::fd::SocketPair const sp;

    // Write from parent side.
    const char* msg = "test";
    EXPECT_EQ(::write(sp.parentFd(), msg, 4), 4);

    // Read from child side.
    char buf[8] = {};
    EXPECT_EQ(::read(sp.childFd(), buf, sizeof(buf)), 4);
    EXPECT_EQ(std::string(buf, 4), "test");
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

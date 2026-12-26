/**
 * @file e2e_FdPassing.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for file descriptor passing via SCM_RIGHTS.
 *
 * Tests the full FD passing flow: creating Unix socket pairs, sending
 * and receiving file descriptors, verifying data integrity through
 * passed FDs, and testing the C interface for FD operations.
 */

#include <cerrno>
#include <cstdio>
#include <stdio.h>
#include <stdlib.h>
#ifdef __linux__

#include "coffin/coffin.h"
#include "coffin/fd/FdPasser.h"

#include <cstring>
#include <gtest/gtest.h>
#include <string>
#include <unistd.h>
#include <vector>

/**
 * @name E2eFdPassingTest
 * @brief Test fixture for FD passing end-to-end tests.
 */
class E2eFdPassingTest : public ::testing::Test {};

/**
 * @name e2e_FdPassing_CreateSocketPairAndSendFd
 * @brief Create a Unix socket pair, send an FD, and receive it on the other end.
 */
TEST_F(E2eFdPassingTest, e2e_FdPassing_CreateSocketPairAndSendFd) {
    coffin::fd::SocketPair const transport;

    // Create a temp file to get an FD.
    char tmpfile[] = "/tmp/coffin_e2e_fd_XXXXXX";
    int const fd = ::mkstemp(tmpfile);
    ASSERT_GE(fd, 0) << "mkstemp failed: " << std::strerror(errno);

    // Write data through the original FD.
    const char* msg = "fd-passing-test-data";
    ASSERT_EQ(::write(fd, msg, std::strlen(msg)), static_cast<ssize_t>(std::strlen(msg)));
    ASSERT_EQ(::lseek(fd, 0, SEEK_SET), 0);

    // Send the FD.
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {fd});

    // Receive the FD.
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);
    EXPECT_GE(received[0], 0);

    // Read through the received FD.
    char buf[64] = {};
    ssize_t const nread = ::read(received[0], buf, sizeof(buf));
    EXPECT_EQ(nread, static_cast<ssize_t>(std::strlen(msg)));
    EXPECT_EQ(std::string(buf, nread), msg);

    ::close(fd);
    ::close(received[0]);
    ::unlink(tmpfile);
}

/**
 * @name e2e_FdPassing_WriteAndReadThroughReceivedFd
 * @brief Write data through a received FD and read it from the original.
 */
TEST_F(E2eFdPassingTest, e2e_FdPassing_WriteAndReadThroughReceivedFd) {
    coffin::fd::SocketPair const transport;

    // Create a pipe.
    int pipe_fds[2];
    ASSERT_EQ(::pipe(pipe_fds), 0);

    // Send the write end.
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe_fds[1]});

    // Receive the write end on the other side.
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);

    // Write through the received FD.
    const char* data = "hello-from-received-fd";
    EXPECT_EQ(::write(received[0], data, std::strlen(data)), static_cast<ssize_t>(std::strlen(data)));

    // Read from the original read end.
    char buf[64] = {};
    ssize_t const nread = ::read(pipe_fds[0], buf, sizeof(buf));
    EXPECT_EQ(nread, static_cast<ssize_t>(std::strlen(data)));
    EXPECT_EQ(std::string(buf, nread), data);

    ::close(pipe_fds[0]);
    ::close(pipe_fds[1]);
    ::close(received[0]);
}

/**
 * @name e2e_FdPassing_DataIntegrity
 * @brief Verify data written through one end is read identically from the other.
 */
TEST_F(E2eFdPassingTest, e2e_FdPassing_DataIntegrity) {
    coffin::fd::SocketPair const transport;

    int pipe_fds[2];
    ASSERT_EQ(::pipe(pipe_fds), 0);

    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe_fds[1]});
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);

    // Write a known pattern.
    std::vector<char> pattern(1024);
    for (int i = 0; i < 1024; ++i) {
        pattern[i] = static_cast<char>(i % 256);
    }
    EXPECT_EQ(::write(received[0], pattern.data(), pattern.size()), static_cast<ssize_t>(pattern.size()));

    // Read and verify.
    std::vector<char> readback(1024);
    ssize_t total = 0;
    while (total < 1024) {
        ssize_t const n = ::read(pipe_fds[0], readback.data() + total, 1024 - total);
        ASSERT_GT(n, 0);
        total += n;
    }
    EXPECT_EQ(pattern, readback);

    ::close(pipe_fds[0]);
    ::close(pipe_fds[1]);
    ::close(received[0]);
}

/**
 * @name e2e_FdPassing_MultipleFdsAtOnce
 * @brief Test passing multiple FDs in a single sendmsg call.
 */
TEST_F(E2eFdPassingTest, e2e_FdPassing_MultipleFdsAtOnce) {
    coffin::fd::SocketPair const transport;

    int pipe1[2];
    int pipe2[2];
    int pipe3[2];
    ASSERT_EQ(::pipe(pipe1), 0);
    ASSERT_EQ(::pipe(pipe2), 0);
    ASSERT_EQ(::pipe(pipe3), 0);

    // Send all three write ends.
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe1[1], pipe2[1], pipe3[1]});

    // Receive all three.
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 3});
    ASSERT_EQ(received.size(), 3U);

    // Verify each received FD works.
    EXPECT_EQ(::write(received[0], "a", 1), 1);
    EXPECT_EQ(::write(received[1], "b", 1), 1);
    EXPECT_EQ(::write(received[2], "c", 1), 1);

    char buf[2] = {};
    EXPECT_EQ(::read(pipe1[0], buf, 1), 1);
    EXPECT_EQ(buf[0], 'a');
    EXPECT_EQ(::read(pipe2[0], buf, 1), 1);
    EXPECT_EQ(buf[0], 'b');
    EXPECT_EQ(::read(pipe3[0], buf, 1), 1);
    EXPECT_EQ(buf[0], 'c');

    for (auto fd : {pipe1[0], pipe1[1], pipe2[0], pipe2[1], pipe3[0], pipe3[1]}) {
        ::close(fd);
    }
    for (auto fd : received) {
        ::close(fd);
    }
}

/**
 * @name e2e_FdPassing_PassStdin
 * @brief Test passing stdin (FD 0) equivalent through the socket.
 */
TEST_F(E2eFdPassingTest, e2e_FdPassing_PassStdin) {
    coffin::fd::SocketPair const transport;

    // Create a pipe to simulate stdin.
    int pipe_fds[2];
    ASSERT_EQ(::pipe(pipe_fds), 0);

    // Send the read end (simulating stdin).
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe_fds[0]});

    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);

    // Write to the write end, read from the received "stdin".
    const char* input = "stdin-data";
    EXPECT_EQ(::write(pipe_fds[1], input, std::strlen(input)), static_cast<ssize_t>(std::strlen(input)));

    char buf[64] = {};
    ssize_t const nread = ::read(received[0], buf, sizeof(buf));
    EXPECT_EQ(nread, static_cast<ssize_t>(std::strlen(input)));
    EXPECT_EQ(std::string(buf, nread), input);

    ::close(pipe_fds[0]);
    ::close(pipe_fds[1]);
    ::close(received[0]);
}

/**
 * @name e2e_FdPassing_CInterfaceSendRecv
 * @brief Test FD passing through the coffin_send_fd / coffin_recv_fd C interface.
 */
TEST_F(E2eFdPassingTest, e2e_FdPassing_CInterfaceSendRecv) {
    coffin::fd::SocketPair const transport;

    int pipe_fds[2];
    ASSERT_EQ(::pipe(pipe_fds), 0);

    // Send via C interface.
    int const send_fd = pipe_fds[1];
    int rc = coffin_send_fd(transport.parentFd(), &send_fd, 1);
    ASSERT_EQ(rc, COFFIN_OK);

    // Receive via C interface.
    int recv_fd = -1;
    rc = coffin_recv_fd(transport.childFd(), &recv_fd, 1);
    ASSERT_EQ(rc, COFFIN_OK);
    EXPECT_GE(recv_fd, 0);

    // Verify the received FD is functional.
    EXPECT_EQ(::write(recv_fd, "x", 1), 1);
    char buf[2] = {};
    EXPECT_EQ(::read(pipe_fds[0], buf, 1), 1);
    EXPECT_EQ(buf[0], 'x');

    ::close(pipe_fds[0]);
    ::close(pipe_fds[1]);
    ::close(recv_fd);
}

/**
 * @name e2e_FdPassing_MaxFdsIsReasonable
 * @brief Verify maxFds returns a reasonable value.
 */
TEST_F(E2eFdPassingTest, e2e_FdPassing_MaxFdsIsReasonable) {
    std::size_t const max = coffin::fd::FdPasser::maxFds();
    EXPECT_GT(max, 0);
    EXPECT_LE(max, 253);  // SCM_MAX_FD is 253 on most kernels.
}

#endif  // __linux__

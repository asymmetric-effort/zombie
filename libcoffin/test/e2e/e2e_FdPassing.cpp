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
#ifdef __linux__

#include "coffin/coffin.h"
#include "coffin/fd/FdPasser.h"

#include <gtest/gtest.h>

#include <array>
#include <cstddef>
#include <cstdint>
#include <fcntl.h>
#include <string>
#include <sys/mman.h>
#include <system_error>
#include <unistd.h>
#include <vector>

namespace {

/// @brief Size in bytes of the buffer for a read, more than each test sends.
constexpr std::size_t kReadSize = 64;

/// @brief Size in bytes of the pattern to send, not more than PIPE_BUF.
constexpr std::size_t kPatternSize = 1024;

/**
 * @name PipeEnds
 * @brief The two ends of a pipe.
 */
struct PipeEnds {
    /// @name writer
    /// @brief The descriptor to write to.
    int writer;
    /// @name reader
    /// @brief The descriptor to read from.
    int reader;
};

/**
 * @name passByte
 * @brief Send one byte through a pipe.
 * @param ends The ends of the pipe.
 * @param value The byte to send.
 * @return The byte that arrived, or 0 if none arrived.
 */
char passByte(const PipeEnds& ends, char value) {
    char arrived = 0;
    const bool passed = ::write(ends.writer, &value, 1) == 1 && ::read(ends.reader, &arrived, 1) == 1;
    return passed ? arrived : '\0';
}

}  // namespace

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

    // Create a file in memory to get an FD.
    int const descriptor = ::memfd_create("coffin-e2e", MFD_CLOEXEC);
    ASSERT_GE(descriptor, 0) << "memfd_create failed: " << std::system_category().message(errno);

    // Write data through the original FD.
    const std::string msg = "fd-passing-test-data";
    ASSERT_EQ(::write(descriptor, msg.data(), msg.size()), msg.size());
    ASSERT_EQ(::lseek(descriptor, 0, SEEK_SET), 0);

    // Send the FD.
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {descriptor});

    // Receive the FD.
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);
    EXPECT_GE(received[0], 0);

    // Read through the received FD.
    std::array<char, kReadSize> buf{};
    EXPECT_EQ(::read(received[0], buf.data(), buf.size()), msg.size());
    EXPECT_EQ(std::string(buf.data()), msg);

    ::close(descriptor);
    ::close(received[0]);
}

/**
 * @name e2e_FdPassing_WriteAndReadThroughReceivedFd
 * @brief Write data through a received FD and read it from the original.
 */
TEST_F(E2eFdPassingTest, e2e_FdPassing_WriteAndReadThroughReceivedFd) {
    coffin::fd::SocketPair const transport;

    // Create a pipe.
    std::array<int, 2> pipe_fds{};
    ASSERT_EQ(::pipe2(pipe_fds.data(), O_CLOEXEC), 0);

    // Send the write end.
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe_fds[1]});

    // Receive the write end on the other side.
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);

    // Write through the received FD.
    const std::string data = "hello-from-received-fd";
    EXPECT_EQ(::write(received[0], data.data(), data.size()), data.size());

    // Read from the original read end.
    std::array<char, kReadSize> buf{};
    EXPECT_EQ(::read(pipe_fds[0], buf.data(), buf.size()), data.size());
    EXPECT_EQ(std::string(buf.data()), data);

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

    std::array<int, 2> pipe_fds{};
    ASSERT_EQ(::pipe2(pipe_fds.data(), O_CLOEXEC), 0);

    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe_fds[1]});
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);

    // Write each value of a byte, and more bytes than one small read returns.
    std::vector<std::uint8_t> pattern;
    pattern.reserve(kPatternSize);
    for (std::size_t index = 0; index < kPatternSize; ++index) {
        pattern.push_back(static_cast<std::uint8_t>(index));
    }
    EXPECT_EQ(::write(received[0], pattern.data(), pattern.size()), pattern.size());

    // A write to a pipe of at most PIPE_BUF bytes is atomic, so one read gets all.
    std::vector<std::uint8_t> readback(kPatternSize);
    EXPECT_EQ(::read(pipe_fds[0], readback.data(), readback.size()), pattern.size());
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

    std::array<std::array<int, 2>, 3> pipes{};
    std::vector<int> write_ends;
    for (auto& ends : pipes) {
        ASSERT_EQ(::pipe2(ends.data(), O_CLOEXEC), 0);
        write_ends.push_back(ends.back());
    }

    coffin::fd::FdPasser::sendFds(transport.parentFd(), write_ends);
    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = pipes.size()});
    ASSERT_EQ(received.size(), pipes.size());

    // Each descriptor must arrive in its position: send a different byte
    // through each one, and read it from the pipe with the same position.
    std::string arrived;
    for (std::size_t index = 0; index < pipes.size(); ++index) {
        arrived +=
            passByte({.writer = received[index], .reader = pipes.at(index).front()}, static_cast<char>('a' + index));
        ::close(received[index]);
        ::close(pipes.at(index).front());
        ::close(pipes.at(index).back());
    }
    EXPECT_EQ(arrived, "abc");
}

/**
 * @name e2e_FdPassing_PassStdin
 * @brief Test passing stdin (FD 0) equivalent through the socket.
 */
TEST_F(E2eFdPassingTest, e2e_FdPassing_PassStdin) {
    coffin::fd::SocketPair const transport;

    // Create a pipe to simulate stdin.
    std::array<int, 2> pipe_fds{};
    ASSERT_EQ(::pipe2(pipe_fds.data(), O_CLOEXEC), 0);

    // Send the read end (simulating stdin).
    coffin::fd::FdPasser::sendFds(transport.parentFd(), {pipe_fds[0]});

    auto received = coffin::fd::FdPasser::recvFds({.socket_fd = transport.childFd(), .expected_count = 1});
    ASSERT_EQ(received.size(), 1U);

    // Write to the write end, read from the received "stdin".
    const std::string input = "stdin-data";
    EXPECT_EQ(::write(pipe_fds[1], input.data(), input.size()), input.size());

    std::array<char, kReadSize> buf{};
    EXPECT_EQ(::read(received[0], buf.data(), buf.size()), input.size());
    EXPECT_EQ(std::string(buf.data()), input);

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

    std::array<int, 2> pipe_fds{};
    ASSERT_EQ(::pipe2(pipe_fds.data(), O_CLOEXEC), 0);

    // Send via C interface.
    int const send_fd = pipe_fds[1];
    int code = coffin_send_fd(transport.parentFd(), &send_fd, 1);
    ASSERT_EQ(code, COFFIN_OK);

    // Receive via C interface.
    int recv_fd = -1;
    code = coffin_recv_fd(transport.childFd(), &recv_fd, 1);
    ASSERT_EQ(code, COFFIN_OK);
    EXPECT_GE(recv_fd, 0);

    // Verify the received FD is functional.
    EXPECT_EQ(::write(recv_fd, "x", 1), 1);
    std::array<char, 2> buf{};
    EXPECT_EQ(::read(pipe_fds[0], buf.data(), 1), 1);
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

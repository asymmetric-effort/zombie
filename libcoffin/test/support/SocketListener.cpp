/**
 * @file SocketListener.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/test/SocketListener.h"

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/FileDescriptor.h"

#include <algorithm>
#include <array>
#include <cerrno>
#include <cstddef>
#include <cstdint>
#include <filesystem>
#include <iterator>
#include <span>
#include <string>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>
#include <vector>

namespace coffin::test {

namespace {

/// @brief Number of bytes to read at a time.
constexpr std::size_t kBufferSize = 4096;

/**
 * @name toSocketAddress
 * @brief Convert an address to the type that the socket functions take.
 * @param address The address of any socket family.
 * @return The same address.
 */
const sockaddr* toSocketAddress(const void* address) { return static_cast<const sockaddr*>(address); }

}  // namespace

/**
 * @name SocketListener
 * @brief Listen on a new socket in the directory for temporary files.
 * @param name The name of the socket file.
 * @throws coffin::SystemException if the socket cannot listen.
 */
SocketListener::SocketListener(const std::string& name)
    : path_(std::filesystem::temp_directory_path() / name), socket_(::socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0)) {
    std::filesystem::remove(path_);
    sockaddr_un address{};
    address.sun_family = AF_UNIX;
    std::ranges::copy(path_.string(), std::begin(address.sun_path));
    if (::bind(socket_.get(), toSocketAddress(&address), sizeof(address)) != 0 || ::listen(socket_.get(), 1) != 0) {
        throw SystemException("cannot listen on " + path_.string(), errno);
    }
}

/**
 * @name ~SocketListener
 * @brief Remove the socket file.
 */
SocketListener::~SocketListener() { ::unlink(path_.c_str()); }

/**
 * @name path
 * @brief Return the path of the socket file.
 * @return The path.
 */
std::string SocketListener::path() const { return path_.string(); }

/**
 * @name receive
 * @brief Accept one client and read until it closes the connection.
 * @return The bytes that the client sent.
 */
std::vector<std::uint8_t> SocketListener::receive() const {
    const coffin::ns::FileDescriptor client(::accept4(socket_.get(), nullptr, nullptr, SOCK_CLOEXEC));
    std::vector<std::uint8_t> data;
    std::array<std::uint8_t, kBufferSize> buffer{};
    for (auto count = ::read(client.get(), buffer.data(), buffer.size()); count > 0;
         count = ::read(client.get(), buffer.data(), buffer.size())) {
        const auto received = std::span(buffer).first(static_cast<std::size_t>(count));
        data.insert(data.end(), received.begin(), received.end());
    }
    return data;
}

}  // namespace coffin::test

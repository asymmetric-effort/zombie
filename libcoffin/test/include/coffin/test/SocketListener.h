/**
 * @file SocketListener.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifndef COFFIN_TEST_SOCKETLISTENER_H
#define COFFIN_TEST_SOCKETLISTENER_H

#include "coffin/ns/FileDescriptor.h"

#include <cstdint>
#include <filesystem>
#include <string>
#include <vector>

namespace coffin::test {

/**
 * @name SocketListener
 * @brief A Unix socket that receives the messages of one client.
 */
class SocketListener {
public:
    /**
     * @name SocketListener
     * @brief Listen on a new socket in the directory for temporary files.
     * @param name The name of the socket file.
     * @throws coffin::SystemException if the socket cannot listen.
     */
    explicit SocketListener(const std::string& name);

    /**
     * @name ~SocketListener
     * @brief Remove the socket file.
     */
    ~SocketListener();

    /// @name SocketListener
    /// @brief Not copyable, because it owns its socket.
    SocketListener(const SocketListener&) = delete;

    /// @name operator=
    /// @brief Not copyable, because it owns its socket.
    SocketListener& operator=(const SocketListener&) = delete;

    /// @name SocketListener
    /// @brief Not movable, because nothing needs to move it.
    SocketListener(SocketListener&&) = delete;

    /// @name operator=
    /// @brief Not movable, because nothing needs to move it.
    SocketListener& operator=(SocketListener&&) = delete;

    /**
     * @name path
     * @brief Return the path of the socket file.
     * @return The path.
     */
    [[nodiscard]] std::string path() const;

    /**
     * @name receive
     * @brief Accept one client and read until it closes the connection.
     * @return The bytes that the client sent.
     */
    [[nodiscard]] std::vector<std::uint8_t> receive() const;

private:
    /// @name path_
    /// @brief The path of the socket file.
    std::filesystem::path path_;
    /// @name socket_
    /// @brief The listening socket.
    coffin::ns::FileDescriptor socket_;
};

}  // namespace coffin::test

#endif  // COFFIN_TEST_SOCKETLISTENER_H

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

    SocketListener(const SocketListener&) = delete;
    SocketListener& operator=(const SocketListener&) = delete;
    SocketListener(SocketListener&&) = delete;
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
    std::filesystem::path path_;         ///< The path of the socket file.
    coffin::ns::FileDescriptor socket_;  ///< The listening socket.
};

}  // namespace coffin::test

#endif  // COFFIN_TEST_SOCKETLISTENER_H

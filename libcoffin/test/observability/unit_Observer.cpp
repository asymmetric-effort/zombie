/**
 * @file unit_Observer.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/observability/Observer.h"
#include <gtest/gtest.h>
#include <cstring>
#include <filesystem>
#include <sys/socket.h>
#include <sys/un.h>
#include <thread>
#include <unistd.h>
#include <vector>

namespace {

/**
 * @name TempSocketServer
 * @brief RAII helper that creates a Unix domain socket server for testing.
 */
class TempSocketServer {
public:
    /**
     * @name TempSocketServer
     * @brief Create a listening Unix domain socket at a temporary path.
     * @param suffix Unique suffix for the socket path.
     */
    explicit TempSocketServer(const std::string& suffix)
        : path_(std::filesystem::temp_directory_path() / ("coffin_obs_" + suffix + ".sock"))
        , listen_fd_(-1) {
        // Remove stale socket.
        std::filesystem::remove(path_);

        listen_fd_ = ::socket(AF_UNIX, SOCK_STREAM, 0);
        if (listen_fd_ < 0) {
            return;
        }

        struct sockaddr_un addr {};
        addr.sun_family = AF_UNIX;
        std::strncpy(addr.sun_path, path_.c_str(), sizeof(addr.sun_path) - 1);

        if (::bind(listen_fd_, reinterpret_cast<struct sockaddr*>(&addr), sizeof(addr)) != 0) {
            ::close(listen_fd_);
            listen_fd_ = -1;
            return;
        }

        if (::listen(listen_fd_, 1) != 0) {
            ::close(listen_fd_);
            listen_fd_ = -1;
            return;
        }
    }

    /**
     * @name ~TempSocketServer
     * @brief Clean up socket and path.
     */
    ~TempSocketServer() {
        if (listen_fd_ >= 0) {
            ::close(listen_fd_);
        }
        std::filesystem::remove(path_);
    }

    TempSocketServer(const TempSocketServer&) = delete;
    TempSocketServer& operator=(const TempSocketServer&) = delete;
    TempSocketServer(TempSocketServer&&) = delete;
    TempSocketServer& operator=(TempSocketServer&&) = delete;

    /**
     * @name path
     * @brief Return the socket path.
     * @return Socket path string.
     */
    [[nodiscard]] std::string path() const { return path_.string(); }

    /**
     * @name listenFd
     * @brief Return the listening fd.
     * @return Listening file descriptor.
     */
    [[nodiscard]] int listenFd() const noexcept { return listen_fd_; }

    /**
     * @name acceptAndRead
     * @brief Accept one connection and read all data until connection closes.
     * @return Data received.
     */
    [[nodiscard]] std::vector<std::uint8_t> acceptAndRead() {
        int client = ::accept(listen_fd_, nullptr, nullptr);
        if (client < 0) {
            return {};
        }
        std::vector<std::uint8_t> data;
        char buf[4096];
        ssize_t n = 0;
        while ((n = ::read(client, buf, sizeof(buf))) > 0) {
            data.insert(data.end(), buf, buf + n);
        }
        ::close(client);
        return data;
    }

private:
    std::filesystem::path path_;
    int listen_fd_;
};

} // anonymous namespace

/**
 * @name unit_Observer_DefaultConstruction
 * @brief Verify that Observer constructs with no sockets configured.
 */
TEST(ObserverTest, unit_Observer_DefaultConstruction) {
    coffin::observability::Observer obs;

    EXPECT_TRUE(obs.logSocketPath().empty());
    EXPECT_TRUE(obs.statsSocketPath().empty());
    EXPECT_FALSE(obs.isLogConnected());
    EXPECT_FALSE(obs.isStatsConnected());
}

/**
 * @name unit_Observer_SetSocketPaths
 * @brief Verify that socket paths can be configured.
 */
TEST(ObserverTest, unit_Observer_SetSocketPaths) {
    TempSocketServer log_server("log_path");
    TempSocketServer stats_server("stats_path");

    ASSERT_GE(log_server.listenFd(), 0);
    ASSERT_GE(stats_server.listenFd(), 0);

    coffin::observability::Observer obs;
    obs.setLogSocket(log_server.path());
    obs.setStatsSocket(stats_server.path());

    EXPECT_EQ(obs.logSocketPath(), log_server.path());
    EXPECT_EQ(obs.statsSocketPath(), stats_server.path());
    EXPECT_TRUE(obs.isLogConnected());
    EXPECT_TRUE(obs.isStatsConnected());
}

/**
 * @name unit_Observer_UnavailableSocketSilent
 * @brief Verify that configuring a non-existent socket does not throw.
 */
TEST(ObserverTest, unit_Observer_UnavailableSocketSilent) {
    coffin::observability::Observer obs;

    // Setting a socket path that does not exist should not throw.
    obs.setLogSocket("/tmp/coffin_nonexistent_log_12345.sock");
    EXPECT_FALSE(obs.isLogConnected());

    // Sending should also not throw.
    coffin::observability::LogEntry entry;
    entry.timestamp_unix_nano = 1000000;
    entry.severity = coffin::observability::Severity::Informational;
    entry.container_id = "test";
    entry.operation = "create";
    std::string msg_text = "test message";
    entry.message.assign(msg_text.begin(), msg_text.end());

    // This should silently do nothing.
    obs.sendLog(entry);
}

/**
 * @name unit_Observer_SendLogData
 * @brief Verify that log data is sent to the socket and is non-empty.
 */
TEST(ObserverTest, unit_Observer_SendLogData) {
    TempSocketServer server("send_log");
    ASSERT_GE(server.listenFd(), 0);

    std::vector<std::uint8_t> received_data;
    std::thread receiver([&server, &received_data]() {
        received_data = server.acceptAndRead();
    });

    {
        coffin::observability::Observer obs;
        obs.setLogSocket(server.path());
        ASSERT_TRUE(obs.isLogConnected());

        coffin::observability::LogEntry entry;
        entry.timestamp_unix_nano = 1234567890;
        entry.severity = coffin::observability::Severity::Warning;
        std::string msg_text = "container warning";
        entry.message.assign(msg_text.begin(), msg_text.end());
        entry.container_id = "ctr-1";
        entry.operation = "start";

        obs.sendLog(entry);
    } // Observer destructor closes socket, triggering receiver EOF.

    receiver.join();

    // Verify we received data: 4-byte length prefix + serialized bytes.
    EXPECT_GT(received_data.size(), 4u);
}

/**
 * @name unit_Observer_SendStatsData
 * @brief Verify that stats data is sent to the socket and is non-empty.
 */
TEST(ObserverTest, unit_Observer_SendStatsData) {
    TempSocketServer server("send_stats");
    ASSERT_GE(server.listenFd(), 0);

    std::vector<std::uint8_t> received_data;
    std::thread receiver([&server, &received_data]() {
        received_data = server.acceptAndRead();
    });

    {
        coffin::observability::Observer obs;
        obs.setStatsSocket(server.path());
        ASSERT_TRUE(obs.isStatsConnected());

        coffin::observability::StatsMessage msg;
        msg.container_id = "ctr-2";
        msg.healthy = true;
        msg.heartbeat = 42;
        msg.memory_bytes = 1048576;
        msg.cpu_usage_usec = 500000;
        msg.pid_count = 3;

        obs.sendStats(msg);
    }

    receiver.join();

    EXPECT_GT(received_data.size(), 4u);
}

/**
 * @name unit_Observer_SerializeLogEntry
 * @brief Verify that serializeLogEntry produces non-empty protobuf-compatible bytes.
 */
TEST(ObserverTest, unit_Observer_SerializeLogEntry) {
    coffin::observability::LogEntry entry;
    entry.timestamp_unix_nano = 999;
    entry.severity = coffin::observability::Severity::Error;
    std::string msg_text = "error occurred";
    entry.message.assign(msg_text.begin(), msg_text.end());
    entry.container_id = "ctr-x";
    entry.operation = "kill";

    auto bytes = coffin::observability::Observer::serializeLogEntry(entry);

    EXPECT_GT(bytes.size(), 0u);
    // Check it starts with a valid protobuf tag (field 1, wire type 0 = varint).
    EXPECT_EQ(bytes[0], 0x08); // (1 << 3) | 0 = 8
}

/**
 * @name unit_Observer_SerializeStatsMessage
 * @brief Verify that serializeStatsMessage produces non-empty protobuf-compatible bytes.
 */
TEST(ObserverTest, unit_Observer_SerializeStatsMessage) {
    coffin::observability::StatsMessage msg;
    msg.healthy = true;
    msg.heartbeat = 100;
    msg.memory_bytes = 2048;
    msg.cpu_usage_usec = 1000;
    msg.pid_count = 1;

    auto bytes = coffin::observability::Observer::serializeStatsMessage(msg);

    EXPECT_GT(bytes.size(), 0u);
    // First byte should be field 1, wire type 0 for healthy=true.
    EXPECT_EQ(bytes[0], 0x08); // (1 << 3) | 0 = 8
}

/**
 * @name unit_Observer_SerializeMinimalLogEntry
 * @brief Verify that serializing a LogEntry with only defaults produces minimal output.
 */
TEST(ObserverTest, unit_Observer_SerializeMinimalLogEntry) {
    coffin::observability::LogEntry entry;
    entry.timestamp_unix_nano = 0;
    entry.severity = coffin::observability::Severity::Unspecified;
    entry.message.clear();
    entry.container_id.clear();
    entry.operation.clear();

    auto bytes = coffin::observability::Observer::serializeLogEntry(entry);

    // All fields are zero/empty proto3 defaults, so they should all be omitted.
    EXPECT_TRUE(bytes.empty());
}

/**
 * @name unit_Observer_MoveConstructor
 * @brief Verify that Observer supports move construction.
 */
TEST(ObserverTest, unit_Observer_MoveConstructor) {
    coffin::observability::Observer obs1;
    obs1.setLogSocket("/tmp/coffin_nonexistent_move.sock");

    coffin::observability::Observer obs2(std::move(obs1));

    EXPECT_EQ(obs2.logSocketPath(), "/tmp/coffin_nonexistent_move.sock");
}

/**
 * @name unit_Observer_SendLogNoSocket
 * @brief Verify that sendLog with no socket configured does not crash.
 */
TEST(ObserverTest, unit_Observer_SendLogNoSocket) {
    coffin::observability::Observer obs;

    coffin::observability::LogEntry entry;
    entry.timestamp_unix_nano = 1;
    std::string msg = "noop";
    entry.message.assign(msg.begin(), msg.end());

    // Should silently do nothing.
    obs.sendLog(entry);
    obs.sendStats(coffin::observability::StatsMessage{});
}

/**
 * @name unit_Observer_StatsExtraEntries
 * @brief Verify serialization with extra stats entries.
 */
TEST(ObserverTest, unit_Observer_StatsExtraEntries) {
    coffin::observability::StatsMessage msg;
    msg.heartbeat = 1;

    coffin::observability::StatsEntry extra;
    std::string key = "custom_metric";
    extra.key.assign(key.begin(), key.end());
    extra.value = 42;
    msg.extra_entries.push_back(extra);

    auto bytes = coffin::observability::Observer::serializeStatsMessage(msg);
    EXPECT_GT(bytes.size(), 0u);
}

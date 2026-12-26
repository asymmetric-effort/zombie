/**
 * @file unit_Observer.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/observability/Observer.h"
#include "coffin/test/SocketListener.h"

#include <gtest/gtest.h>

#include <cstdint>
#include <string>
#include <thread>
#include <vector>

namespace {

/**
 * @name toBytes
 * @brief Convert a text to the bytes of a message.
 * @param text The text.
 * @return Its bytes.
 */
std::vector<std::uint8_t> toBytes(const std::string& text) { return {text.begin(), text.end()}; }

/**
 * @name framed
 * @brief Put the length of a message before it, as the receivers expect.
 * @param message The serialized message, shorter than 256 bytes.
 * @return A length of 4 bytes in big-endian order, then the message.
 */
std::vector<std::uint8_t> framed(const std::vector<std::uint8_t>& message) {
    std::vector<std::uint8_t> bytes = {0, 0, 0, static_cast<std::uint8_t>(message.size())};
    bytes.insert(bytes.end(), message.begin(), message.end());
    return bytes;
}

}  // namespace

/**
 * @name unit_Observer_DefaultConstruction
 * @brief Verify that Observer constructs with no sockets configured.
 */
TEST(ObserverTest, unit_Observer_DefaultConstruction) {
    coffin::observability::Observer const obs;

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
    const coffin::test::SocketListener log_server("coffin_obs_log_path.sock");
    const coffin::test::SocketListener stats_server("coffin_obs_stats_path.sock");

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
    const coffin::observability::LogEntry entry{
        .timestamp_unix_nano = 1000000,
        .severity = coffin::observability::Severity::Informational,
        .message = toBytes("test message"),
        .container_id = "test",
        .operation = "create",
    };

    // This should silently do nothing.
    obs.sendLog(entry);
}

/**
 * @name unit_Observer_SendLogData
 * @brief Verify that log data is sent to the socket and is non-empty.
 */
TEST(ObserverTest, unit_Observer_SendLogData) {
    const coffin::test::SocketListener server("coffin_obs_send_log.sock");

    std::vector<std::uint8_t> received_data;
    std::vector<std::uint8_t> expected;
    std::thread receiver([&server, &received_data]() { received_data = server.receive(); });

    {
        coffin::observability::Observer obs;
        obs.setLogSocket(server.path());
        ASSERT_TRUE(obs.isLogConnected());

        const coffin::observability::LogEntry entry{
            .timestamp_unix_nano = 1234567890,
            .severity = coffin::observability::Severity::Warning,
            .message = toBytes("container warning"),
            .container_id = "ctr-1",
            .operation = "start",
        };

        expected = framed(coffin::observability::Observer::serializeLogEntry(entry));
        obs.sendLog(entry);
    }  // Observer destructor closes socket, triggering receiver EOF.

    receiver.join();

    EXPECT_EQ(received_data, expected);
}

/**
 * @name unit_Observer_SendStatsData
 * @brief Verify that stats data is sent to the socket and is non-empty.
 */
TEST(ObserverTest, unit_Observer_SendStatsData) {
    const coffin::test::SocketListener server("coffin_obs_send_stats.sock");

    std::vector<std::uint8_t> received_data;
    std::vector<std::uint8_t> expected;
    std::thread receiver([&server, &received_data]() { received_data = server.receive(); });

    {
        coffin::observability::Observer obs;
        obs.setStatsSocket(server.path());
        ASSERT_TRUE(obs.isStatsConnected());

        const coffin::observability::StatsMessage msg{
            .container_id = "ctr-2",
            .healthy = true,
            .heartbeat = 42,
            .memory_bytes = 1048576,
            .cpu_usage_usec = 500000,
            .pid_count = 3,
            .extra_entries = {},
        };

        expected = framed(coffin::observability::Observer::serializeStatsMessage(msg));
        obs.sendStats(msg);
    }

    receiver.join();

    EXPECT_EQ(received_data, expected);
}

/**
 * @name unit_Observer_SerializeLogEntry
 * @brief Verify that serializeLogEntry produces non-empty protobuf-compatible bytes.
 */
TEST(ObserverTest, unit_Observer_SerializeLogEntry) {
    const coffin::observability::LogEntry entry{
        .timestamp_unix_nano = 999,
        .severity = coffin::observability::Severity::Error,
        .message = toBytes("error occurred"),
        .container_id = "ctr-x",
        .operation = "kill",
    };

    auto bytes = coffin::observability::Observer::serializeLogEntry(entry);

    EXPECT_GT(bytes.size(), 0U);
    // Check it starts with a valid protobuf tag (field 1, wire type 0 = varint).
    EXPECT_EQ(bytes[0], 0x08);  // (1 << 3) | 0 = 8
}

/**
 * @name unit_Observer_SerializeStatsMessage
 * @brief Verify that serializeStatsMessage produces non-empty protobuf-compatible bytes.
 */
TEST(ObserverTest, unit_Observer_SerializeStatsMessage) {
    const coffin::observability::StatsMessage msg{
        .container_id = {},
        .healthy = true,
        .heartbeat = 100,
        .memory_bytes = 2048,
        .cpu_usage_usec = 1000,
        .pid_count = 1,
        .extra_entries = {},
    };

    auto bytes = coffin::observability::Observer::serializeStatsMessage(msg);

    EXPECT_GT(bytes.size(), 0U);
    // First byte should be field 1, wire type 0 for healthy=true.
    EXPECT_EQ(bytes[0], 0x08);  // (1 << 3) | 0 = 8
}

/**
 * @name unit_Observer_SerializeMinimalLogEntry
 * @brief Verify that serializing a LogEntry with only defaults produces minimal output.
 */
TEST(ObserverTest, unit_Observer_SerializeMinimalLogEntry) {
    const coffin::observability::LogEntry entry{
        .timestamp_unix_nano = 0,
        .severity = coffin::observability::Severity::Unspecified,
        .message = {},
        .container_id = {},
        .operation = {},
    };

    auto bytes = coffin::observability::Observer::serializeLogEntry(entry);

    // All fields are zero/empty proto3 defaults, so they should all be omitted.
    EXPECT_TRUE(bytes.empty());
}

/**
 * @name unit_Observer_SendLogNoSocket
 * @brief Verify that sendLog with no socket configured does not crash.
 */
TEST(ObserverTest, unit_Observer_SendLogNoSocket) {
    coffin::observability::Observer obs;

    const coffin::observability::LogEntry entry{
        .timestamp_unix_nano = 1,
        .message = toBytes("noop"),
        .container_id = {},
        .operation = {},
    };

    // Should silently do nothing.
    obs.sendLog(entry);
    obs.sendStats(coffin::observability::StatsMessage{});
}

/**
 * @name unit_Observer_StatsExtraEntries
 * @brief Verify serialization with extra stats entries.
 */
TEST(ObserverTest, unit_Observer_StatsExtraEntries) {
    const coffin::observability::StatsMessage msg{
        .container_id = {},
        .heartbeat = 1,
        .extra_entries = {{.key = toBytes("custom_metric"), .value = 42}},
    };

    auto bytes = coffin::observability::Observer::serializeStatsMessage(msg);
    EXPECT_GT(bytes.size(), 0U);
}

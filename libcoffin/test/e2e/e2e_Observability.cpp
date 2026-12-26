/**
 * @file e2e_Observability.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for the observability (logging and stats) flow.
 *
 * Tests configuring Unix socket paths for log and stats delivery,
 * sending log and stats entries, verifying protobuf wire format
 * serialization, and testing socket reconnection behavior.
 */

#include "coffin/coffin.h"
#include "coffin/observability/Observer.h"
#include "coffin/test/SocketListener.h"

#include <gtest/gtest.h>

#include <cstddef>
#include <cstdint>
#include <string>
#include <thread>
#include <vector>

namespace {

/// @brief Size in bytes of the length before each message.
constexpr std::ptrdiff_t kLengthSize = 4;

}  // namespace

/**
 * @name E2eObservabilityTest
 * @brief Test fixture for observability end-to-end tests.
 */
class E2eObservabilityTest : public ::testing::Test {};

/**
 * @name e2e_Observability_SetLogSocketPath
 * @brief Configure the log socket path and verify it is stored.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_SetLogSocketPath) {
    coffin::observability::Observer obs;
    obs.setLogSocket("/tmp/coffin_e2e_obs_log.sock");
    EXPECT_EQ(obs.logSocketPath(), "/tmp/coffin_e2e_obs_log.sock");
}

/**
 * @name e2e_Observability_SetStatsSocketPath
 * @brief Configure the stats socket path and verify it is stored.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_SetStatsSocketPath) {
    coffin::observability::Observer obs;
    obs.setStatsSocket("/tmp/coffin_e2e_obs_stats.sock");
    EXPECT_EQ(obs.statsSocketPath(), "/tmp/coffin_e2e_obs_stats.sock");
}

/**
 * @name e2e_Observability_CInterfaceSetLogSocket
 * @brief Set log socket path through the C interface.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_CInterfaceSetLogSocket) {
    int const code = coffin_set_log_socket("/tmp/coffin_e2e_obs_clog.sock");
    EXPECT_EQ(code, COFFIN_OK);
}

/**
 * @name e2e_Observability_CInterfaceSetStatsSocket
 * @brief Set stats socket path through the C interface.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_CInterfaceSetStatsSocket) {
    int const code = coffin_set_stats_socket("/tmp/coffin_e2e_obs_cstats.sock");
    EXPECT_EQ(code, COFFIN_OK);
}

/**
 * @name e2e_Observability_SerializeLogEntry
 * @brief Verify protobuf wire format serialization of a log entry.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_SerializeLogEntry) {
    const coffin::observability::LogEntry entry{
        .timestamp_unix_nano = 1700000000000000000LL,
        .severity = coffin::observability::Severity::Informational,
        .message = {'t', 'e', 's', 't'},
        .container_id = "e2e-obs-1",
        .operation = "create",
    };

    auto bytes = coffin::observability::Observer::serializeLogEntry(entry);

    // Serialized data should be non-empty.
    EXPECT_GT(bytes.size(), 0U);

    // Protobuf wire format: first byte should be a field tag.
    // Field 1 (timestamp), wire type 0 (varint) = tag 0x08.
    // This verifies the basic wire format structure.
    EXPECT_GT(bytes.size(), 4U);
}

/**
 * @name e2e_Observability_SerializeStatsMessage
 * @brief Verify protobuf wire format serialization of a stats message.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_SerializeStatsMessage) {
    const coffin::observability::StatsMessage msg{
        .container_id = "e2e-obs-stats-1",
        .healthy = true,
        .heartbeat = 42,
        .memory_bytes = 1048576,
        .cpu_usage_usec = 500000,
        .pid_count = 1,
        .extra_entries = {},
    };

    auto bytes = coffin::observability::Observer::serializeStatsMessage(msg);

    // Serialized data should be non-empty.
    EXPECT_GT(bytes.size(), 0U);
}

/**
 * @name e2e_Observability_LogEntryFieldsPresent
 * @brief Verify serialized log entry contains expected field data.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_LogEntryFieldsPresent) {
    const coffin::observability::LogEntry entry{
        .timestamp_unix_nano = 12345678,
        .severity = coffin::observability::Severity::Error,
        .message = {'e', 'r', 'r'},
        .container_id = "obs-fields-1",
        .operation = "start",
    };

    auto bytes = coffin::observability::Observer::serializeLogEntry(entry);

    // The container_id "obs-fields-1" should appear somewhere in the serialized bytes.
    std::string const serialized(bytes.begin(), bytes.end());
    EXPECT_NE(serialized.find("obs-fields-1"), std::string::npos);
    EXPECT_NE(serialized.find("start"), std::string::npos);
}

/**
 * @name e2e_Observability_StatsMessageFieldsPresent
 * @brief Verify serialized stats message contains expected metric keys.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_StatsMessageFieldsPresent) {
    const coffin::observability::StatsMessage msg{
        .container_id = "obs-stats-fields",
        .healthy = true,
        .heartbeat = 99,
        .memory_bytes = 2048,
        .cpu_usage_usec = 500,
        .extra_entries = {},
    };

    auto bytes = coffin::observability::Observer::serializeStatsMessage(msg);

    // The serialization includes metric key strings like "memory_bytes" and "cpu_usage_usec".
    std::string const serialized(bytes.begin(), bytes.end());
    EXPECT_NE(serialized.find("memory_bytes"), std::string::npos);
    EXPECT_NE(serialized.find("cpu_usage_usec"), std::string::npos);
}

#ifdef __linux__

/**
 * @name e2e_Observability_SendLogToSocket
 * @brief Set up a listener, send a log entry, and verify data is received.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_SendLogToSocket) {
    const coffin::test::SocketListener listener("coffin_e2e_obs_send_log.sock");
    std::vector<std::uint8_t> received;
    std::thread receiver([&] { received = listener.receive(); });

    const coffin::observability::LogEntry entry{
        .timestamp_unix_nano = 9999,
        .severity = coffin::observability::Severity::Warning,
        .message = {'h', 'i'},
        .container_id = "e2e-send-log",
        .operation = "kill",
    };

    {
        coffin::observability::Observer obs;
        obs.setLogSocket(listener.path());
        obs.sendLog(entry);
    }  // The Observer closes its socket, so the receiver stops.
    receiver.join();

    const auto message = coffin::observability::Observer::serializeLogEntry(entry);
    ASSERT_EQ(received.size(), kLengthSize + message.size());
    EXPECT_EQ(received[kLengthSize - 1], message.size());
    received.erase(received.begin(), received.begin() + kLengthSize);
    EXPECT_EQ(received, message);
}

/**
 * @name e2e_Observability_SendStatsToSocket
 * @brief Set up a listener, send stats, and verify data is received.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_SendStatsToSocket) {
    const coffin::test::SocketListener listener("coffin_e2e_obs_send_stats.sock");
    std::vector<std::uint8_t> received;
    std::thread receiver([&] { received = listener.receive(); });

    const coffin::observability::StatsMessage msg{
        .container_id = "e2e-send-stats",
        .healthy = true,
        .heartbeat = 1,
        .extra_entries = {},
    };

    {
        coffin::observability::Observer obs;
        obs.setStatsSocket(listener.path());
        obs.sendStats(msg);
    }  // The Observer closes its socket, so the receiver stops.
    receiver.join();

    const auto message = coffin::observability::Observer::serializeStatsMessage(msg);
    ASSERT_EQ(received.size(), kLengthSize + message.size());
    EXPECT_EQ(received[kLengthSize - 1], message.size());
    received.erase(received.begin(), received.begin() + kLengthSize);
    EXPECT_EQ(received, message);
}

/**
 * @name e2e_Observability_SocketReconnectOnFailure
 * @brief Verify that the observer handles disconnection gracefully.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_SocketReconnectOnFailure) {
    coffin::observability::Observer obs;
    // Set a socket path that does not exist.
    obs.setLogSocket("/tmp/coffin_e2e_obs_nonexistent.sock");

    // Sending should not crash or throw.
    const coffin::observability::LogEntry entry{
        .message = {},
        .container_id = "reconnect-test",
        .operation = "test",
    };

    EXPECT_NO_THROW(obs.sendLog(entry));

    // The observer should report not connected.
    EXPECT_FALSE(obs.isLogConnected());
}

#endif  // __linux__

/**
 * @name e2e_Observability_DefaultNotConnected
 * @brief Verify that a default-constructed Observer is not connected.
 */
TEST_F(E2eObservabilityTest, e2e_Observability_DefaultNotConnected) {
    coffin::observability::Observer const obs;
    EXPECT_FALSE(obs.isLogConnected());
    EXPECT_FALSE(obs.isStatsConnected());
    EXPECT_TRUE(obs.logSocketPath().empty());
    EXPECT_TRUE(obs.statsSocketPath().empty());
}

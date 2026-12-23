/**
 * @file Container.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Container implementation for libcoffin.
 */

#include "coffin/container/Container.h"
#include "coffin/common/exceptions/CoffinException.h"
#include <memory>
#include <utility>

namespace coffin::container {

/**
 * @name stateToString
 * @brief Convert a ContainerState enum to its string representation.
 * @param state The container state to convert.
 * @return String representation of the state.
 */
const char* stateToString(ContainerState state) noexcept {
    switch (state) {
        case ContainerState::Created: return "created";
        case ContainerState::Running: return "running";
        case ContainerState::Stopped: return "stopped";
    }
    return "unknown";
}

/**
 * @name Container
 * @brief Construct a container from an ID and an OCI bundle.
 * @param id Unique container identifier.
 * @param bundle The OCI bundle for this container.
 */
Container::Container(std::string id, oci::Bundle bundle)
    : id_(std::move(id))
    , state_(ContainerState::Created)
    , bundle_(std::move(bundle))
#ifdef __linux__
    , ns_manager_(std::make_unique<ns::NamespaceManager>(bundle_.rootfsPath(), id_))
#endif
{}

/**
 * @name id
 * @brief Return the container identifier.
 * @return Container identifier string.
 */
const std::string& Container::id() const noexcept {
    return id_;
}

/**
 * @name state
 * @brief Return the current container state.
 * @return Current ContainerState.
 */
ContainerState Container::state() const noexcept {
    return state_;
}

/**
 * @name bundle
 * @brief Return a const reference to the OCI bundle.
 * @return Const reference to the OCI bundle.
 */
const oci::Bundle& Container::bundle() const noexcept {
    return bundle_;
}

/**
 * @name start
 * @brief Transition the container from Created to Running state.
 * @throws coffin::CoffinException if the container is not in Created state.
 */
void Container::start() {
    if (state_ != ContainerState::Created) {
        throw CoffinException("container " + id_ + " is not in created state");
    }
    state_ = ContainerState::Running;
}

/**
 * @name stop
 * @brief Transition the container to Stopped state.
 * @throws coffin::CoffinException if the container is not in Running state.
 */
void Container::stop() {
    if (state_ != ContainerState::Running) {
        throw CoffinException("container " + id_ + " is not in running state");
    }
    state_ = ContainerState::Stopped;
}

/**
 * @name kill
 * @brief Send a signal to the container (placeholder).
 * @param signal Signal number to send.
 * @throws coffin::CoffinException if the container is not in Running state.
 */
void Container::kill([[maybe_unused]] int signal) {
    if (state_ != ContainerState::Running) {
        throw CoffinException("container " + id_ + " is not in running state");
    }
    // Placeholder: actual signal sending will be implemented in Story 2.3.
    state_ = ContainerState::Stopped;
}

} // namespace coffin::container

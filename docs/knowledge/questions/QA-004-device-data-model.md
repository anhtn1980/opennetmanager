# QA-004 — How are devices and IPs modeled?

**Status:** Accepted

A Device has many Interfaces. IPAddress is an address value; AddressAssignment links it to an interface over time. An IP address must not be used as the device's primary identity because addresses can change and devices can have multiple interfaces and addresses.

#!/bin/bash

# Variable to store the log messages
log=""

# Get the throttled state using vcgencmd (common on Raspberry Pi)
throttled=$(vcgencmd get_throttled)
value=$(echo $throttled | cut -d'=' -f2)

# Convert hex to decimal
dec_value=$((value))
current_status=$((dec_value & 0xF))

# Check if any bits are set (value > 0 means some throttling condition has occurred)
if [ $current_status -ne 0 ]; then
    log="WARNING: Pi is currently throttling! Throttled state: $throttled"
    
    # Check individual bits and append specific conditions to the log string
    if [ $((dec_value & (1<<0))) -ne 0 ]; then log="$log Bit 0: Under-voltage detected"; fi
    if [ $((dec_value & (1<<1))) -ne 0 ]; then log="$log Bit 1: Arm frequency capped"; fi
    if [ $((dec_value & (1<<2))) -ne 0 ]; then log="$log Bit 2: Currently throttled"; fi
    if [ $((dec_value & (1<<3))) -ne 0 ]; then log="$log Bit 3: Soft temperature limit active"; fi
#    if [ $((dec_value & (1<<16))) -ne 0 ]; then log="$log\nBit 16: Under-voltage has occurred"; fi
#    if [ $((dec_value & (1<<17))) -ne 0 ]; then log="$log\nBit 17: Arm frequency capping has occurred"; fi
#    if [ $((dec_value & (1<<18))) -ne 0 ]; then log="$log\nBit 18: Throttling has occurred"; fi
#    if [ $((dec_value & (1<<19))) -ne 0 ]; then log="$log\nBit 19: Soft temperature limit has occurred"; fi

    # Send the entire log as an ntfy notification
    notify pi-alerts "$log"
fi

#!/bin/bash

temp=$(cat /sys/class/thermal/thermal_zone0/temp)
temp_c=$(awk "BEGIN {printf \"%.2f\", $temp / 1000}")

if [ $(awk "BEGIN {print ($temp_c > 70) ? 1 : 0}") -eq 1 ]; then
    notify pi-alerts "Warning: CPU temperature is $temp_c°C"
fi

#!/bin/bash

# Ensure local user binaries are in the PATH (needed when run from cron/startup)
export PATH="/home/gautam/.local/bin:$PATH"

# Function to generate the report
generate_report() {
    # 1. SYSINFO-GO-SERVER
    echo "[SYSINFO-SERVER]"
    if systemctl list-units --full -all | grep -Fq "sysinfo-server.service"; then
        sudo systemctl status sysinfo-server | grep "Active:" | sed 's/^[ \t]*//'
    else
        echo "Service not found or inactive"
    fi
    echo ""

    # 2. FOLIO
    echo "[FOLIO]"
    if systemctl is-active --quiet folio; then
        # /api/display returns 401 without an access token, so any HTTP response means the server is up
        FOLIO_STATUS=$(curl -s -o /dev/null -w "%{http_code}" --max-time 3 http://127.0.0.1:8080/api/display)
        if [ "$FOLIO_STATUS" -ne 000 ]; then
            echo "Active (responding on :8080)"
        else
            echo "Service running, not responding on :8080"
        fi
    else
        echo "Folio service down"
    fi
    echo ""

    # 3. DOCKER
    echo "[DOCKER]"
    if systemctl is-active --quiet docker; then
        sudo systemctl status docker | grep "Active:" | sed 's/^[ \t]*//'
        # One section per container, stopped ones included; named by compose service, else by container name
        sudo docker ps -a --format '{{.Label "com.docker.compose.service"}}|{{.Names}}|{{.Status}}' |
            while IFS='|' read -r service name status; do
                section=${service:-$name}
                echo ""
                echo "[DOCKER: ${section^^}]"
                echo "$status"
            done
    else
        echo "Not active"
    fi
    echo ""

    # 4. CLOUDFLARED
    echo "[CLOUDFLARED]"
    if systemctl is-active --quiet cloudflared; then
        # /ready on the local metrics port reports the tunnel connections to Cloudflare
        CF_CONNECTIONS=$(curl -s --max-time 3 http://127.0.0.1:20241/ready | grep -o '"readyConnections":[0-9]*' | cut -d: -f2)
        echo "Active (tunnel connections: ${CF_CONNECTIONS:-unknown})"
    else
        echo "Not active"
    fi
    echo ""

    # 6. EXCALIDRAW-CANVAS
    echo "[EXCALIDRAW-CANVAS]"
    if systemctl is-active --quiet excalidraw-canvas.service; then
        # Requests without an Access token get 403, so any HTTP response means the server is up
        CANVAS_STATUS=$(curl -s -o /dev/null -w "%{http_code}" --max-time 3 http://127.0.0.1:8095/)
        if [ "$CANVAS_STATUS" -ne 000 ]; then
            echo "Active (responding on :8095)"
        else
            echo "Service running, not responding on :8095"
        fi
    else
        echo "Excalidraw-canvas service down"
    fi
    echo ""

    # 7. CHRONICLE
    echo "[CHRONICLE]"
    if systemctl is-active --quiet chronicle.service; then
        # A GET on the ingest path answers 405 (POST only), so 405 means the server is up
        CHRONICLE_STATUS=$(curl -s -o /dev/null -w "%{http_code}" --max-time 3 http://127.0.0.1:8300/owntracks/pub)
        if [ "$CHRONICLE_STATUS" -eq 405 ]; then
            echo "Active (responding on :8300)"
        else
            echo "Service running, not responding on :8300 (HTTP $CHRONICLE_STATUS)"
        fi
    else
        echo "Chronicle service down"
    fi
    echo ""

    # 8. LIFEOS-ADMIN (Go API + React app, one binary)
    echo "[LIFEOS-ADMIN]"
    if systemctl is-active --quiet lifeos-admin.service; then
        # Requests without a valid Access token get 403, so any HTTP response means the server is up
        LIFEOS_STATUS=$(curl -s -o /dev/null -w "%{http_code}" --max-time 3 http://127.0.0.1:8600/)
        if [ "$LIFEOS_STATUS" -ne 000 ]; then
            echo "Active (responding on :8600)"
        else
            echo "Service running, not responding on :8600"
        fi
    else
        echo "Lifeos-admin service down"
    fi
}

# Capture output
log=$(generate_report)

# Send to ntfy as plain text
notify pi-health "$log"

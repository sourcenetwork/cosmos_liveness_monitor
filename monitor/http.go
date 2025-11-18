package monitor

import (
	"net/http"
)

func HandleHTTP(status *ChainStatusSync) {
	http.HandleFunc("/liveness", func(w http.ResponseWriter, r *http.Request) {
		st := status.GetStatus()
		if st.Healthy {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
}

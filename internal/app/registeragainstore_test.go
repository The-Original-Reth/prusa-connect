package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/connector/xbuddy"
	"github.com/prusa3d/prusa-connect/internal/platform/devicestore"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi/connectorapitest"
)

// The driver's own tests keep the registration table in a map. These run the
// driver over the host's database, which has an index on the table.

// printerDoor is one process: a driver in mode token over store, and the two
// registration requests a printer makes of it.
type printerDoor struct {
	driver *xbuddy.Driver
	url    string
}

func openPrinterDoor(t *testing.T, store *devicestore.Registrations) printerDoor {
	t.Helper()

	driver := xbuddy.NewDriver(xbuddy.ModeToken, 4, 0, "", nil)
	require.NoError(t, driver.UseRegistrations(t.Context(), "xbuddy", "printer", store))

	handler, err := driver.Handler(connectorapitest.NewHost(driver.Baseline()))
	require.NoError(t, err)

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return printerDoor{driver: driver, url: server.URL}
}

// register is POST /p/register. It returns the status and the Code header.
func (d printerDoor) register(t *testing.T, fingerprint string) (int, string) {
	t.Helper()

	body := fmt.Sprintf(`{"sn":"SN-1","fingerprint":%q,"printer_type":"7.1.0","firmware":"6.4.0-0"}`, fingerprint)

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		d.url+"/p/register", strings.NewReader(body))
	require.NoError(t, err)

	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)

	defer func() { _ = response.Body.Close() }()

	return response.StatusCode, response.Header.Get("Code")
}

// poll is GET /p/register. It returns the status and the Token header.
func (d printerDoor) poll(t *testing.T, code string) (int, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, d.url+"/p/register", nil)
	require.NoError(t, err)

	request.Header.Set("Code", code)

	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)

	defer func() { _ = response.Body.Close() }()

	return response.StatusCode, response.Header.Get("Token")
}

// TestASecondRegistrationIsKeptInTheHostDatabase is a printer that holds a
// token and registers again. Its request has to be stored beside the row the
// printer keeps, be there after a restart, and take that row's place when an
// operator approves it.
func TestASecondRegistrationIsKeptInTheHostDatabase(t *testing.T) {
	t.Parallel()

	host := testHost(t)

	store, err := devicestore.NewRegistrations(host.db, host.engine, nil)
	require.NoError(t, err)

	first := openPrinterDoor(t, store)

	status, held := first.register(t, "FP-1")
	require.Equal(t, http.StatusOK, status)

	_, err = first.driver.Approve(t.Context(), held, "user:ada")
	require.NoError(t, err)

	status, _ = first.poll(t, held)
	require.Equal(t, http.StatusOK, status)

	status, asked := first.register(t, "FP-1")
	require.Equal(t, http.StatusOK, status, "the database refused the request that waits beside the printer's row")
	require.NotEqual(t, held, asked)

	// The process comes back over the same database.
	second := openPrinterDoor(t, store)

	waiting := second.driver.Pending()
	require.Len(t, waiting, 1, "the waiting request was not there after a restart")
	require.Equal(t, asked, waiting[0].Code)

	_, err = second.driver.Approve(t.Context(), asked, "user:ada")
	require.NoError(t, err)

	status, token := second.poll(t, asked)
	require.Equal(t, http.StatusOK, status)
	require.NotEmpty(t, token)

	rows, err := store.Load(t.Context(), "xbuddy")
	require.NoError(t, err)
	require.Len(t, rows, 1, "the row that was replaced is still stored")
	require.Equal(t, asked, rows[0].Code)
	require.True(t, rows[0].Approved)
}

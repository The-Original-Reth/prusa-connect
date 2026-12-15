### Fixed
- A print whose send was stopped no longer starts, also when the file reached the printer anyway. Such a transfer is recorded as cancelled.
- The start command of a print is never kept for a printer that is away. Printing a file the printer already holds is refused at once while the printer is away.

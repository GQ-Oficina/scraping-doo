$( ".jaxemail" ).on('submit', function ( e ) {

	e.preventDefault(); // Prevents default form submission

	// ** Old Path
	//var url = location.protocol + "//" + location.host + "/ajax.php"; // the script where you handle the form input.

	// ** New Path ( defined in config.js )
	var url = ajaxPath;
	var doReload = ("boolean" == typeof $( this ).data( 'reload' )) ? $( this ).data( 'reload' ) : true;
	$.ajax( {
		type     : "GET",
		url      : url,
		data     : $( this ).serialize(), // serializes the form's elements.
		qty_input: $( this ),
		success  : function ( ret, status, xhr ) {
			var vm = this;
			if ( "sent" == String( ret ).toLowerCase()) {
				this.qty_input.find( 'button' )
					//.attr( "disabled", "disabled" )

					// Fade out, then run after completion
					.fadeOut( 'fast', function() {
						$( this ).html( 'Message Sent' ).fadeIn( 'slow' );

						// Reload Page?
						if ( true == doReload ) {

							// Give it a little delay before reloading
							setTimeout( function () {
								location.reload();
							}, 500 );
						}
					});
			}else {
				console.error( ret );
			}
		}
	} );

	//return false; // avoid to execute the actual submit of the form.
} );

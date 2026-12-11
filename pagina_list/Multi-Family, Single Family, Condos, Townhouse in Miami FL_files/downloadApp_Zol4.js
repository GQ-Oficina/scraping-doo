$('#mobileform').on('valid-form', function (event) {
    event.preventDefault();
    var data = $(this).serialize();

    $.ajax({
        url: ajaxPath,
        data: data,
        method: "POST",

        success: function (result) {
            $('#text-sent').collapse('show');
        }
    });
})
